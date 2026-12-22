// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package httpserver

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	cv "github.com/oddbit-project/blueprint/provider/httpserver/request/validator"
	"github.com/oddbit-project/blueprint/provider/httpserver/response"
)

var validatorOnce sync.Once

// registerValidators registers custom validators and tag name function
// with Gin's validator engine. Safe to call multiple times via sync.Once.
func registerValidators() {
	validatorOnce.Do(func() {
		if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
			// Register tag name function to use JSON field names in error messages
			v.RegisterTagNameFunc(func(fld reflect.StructField) string {
				name := fld.Tag.Get("json")
				if name == "" || name == "-" {
					return fld.Name
				}
				// Handle "fieldname,omitempty" case
				if idx := strings.Index(name, ","); idx != -1 {
					name = name[:idx]
				}
				return name
			})

			if err := v.RegisterValidation("securepassword", cv.ValidateSecurePassword); err != nil {
				panic(err)
			}
		}
	})
}

const (
	fieldErrMsg = "Error: Field validation failed on the '%s' validator"
)

// ValidationError represents a field validation error
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Validator interface for custom validation logic
// Implement this interface on your request structs to add custom validation
// that runs after binding validation succeeds
type Validator interface {
	Validate() error
}

// FieldError wraps validation errors with field path context
type FieldError struct {
	Field string
	Err   error
}

func (e *FieldError) Error() string {
	return e.Err.Error()
}

func (e *FieldError) Unwrap() error {
	return e.Err
}

// NewFieldError creates a custom validation error for a specific field
// Use this in your Validate() method to return field-specific errors
//
// Example:
//
//	func (r *LoginRequest) Validate() error {
//	    if r.Username == "admin" && len(r.Password) < 12 {
//	        return NewFieldError("password", "admin password must be at least 12 characters")
//	    }
//	    return nil
//	}
//
// This will produce: {"field": "password", "message": "admin password must be at least 12 characters"}
// For nested structs: {"field": "address.password", "message": "..."}
func NewFieldError(field string, message string) error {
	return &FieldError{
		Field: field,
		Err:   errors.New(message),
	}
}

// validateNested recursively validates structs that implement Validator interface
func validateNested(obj interface{}, path string) error {
	return validateValue(reflect.ValueOf(obj), path, true)
}

// validateValue calls Validate() on val, if self is true and val or a pointer to it implements Validator, and
// recurses into struct fields, slices, arrays, and maps
func validateValue(val reflect.Value, path string, self bool) error {
	if val.Kind() == reflect.Interface {
		val = val.Elem()
	}

	// Skip nil pointers and nil interfaces entirely
	if !val.IsValid() || (val.Kind() == reflect.Pointer && val.IsNil()) {
		return nil
	}

	// Work on an addressable value, so that pointer receiver methods are found; map values and the contents of
	// interfaces are not addressable, and are copied
	if val.Kind() != reflect.Pointer {
		if !val.CanAddr() {
			addressable := reflect.New(val.Type()).Elem()
			addressable.Set(val)
			val = addressable
		}
		val = val.Addr()
	}

	if self {
		if v, ok := val.Interface().(Validator); ok {
			if err := v.Validate(); err != nil {
				return &FieldError{Field: path, Err: err}
			}
		}
	}
	val = val.Elem()

	switch val.Kind() {
	case reflect.Pointer, reflect.Interface:
		return validateValue(val, path, true)

	case reflect.Struct:
		for i := 0; i < val.NumField(); i++ {
			field := val.Field(i)
			fieldType := val.Type().Field(i)
			if !fieldType.IsExported() && fieldType.Anonymous && field.Kind() == reflect.Struct {
				// its exported fields are decoded as fields of the parent
				if err := validateValue(field, path, false); err != nil {
					return err
				}
				continue
			}
			if !fieldType.IsExported() || !field.CanInterface() {
				continue
			}

			// Build field path using JSON tag name
			fieldName := fieldType.Name
			if jsonTag := fieldType.Tag.Get("json"); jsonTag != "" && jsonTag != "-" {
				// Extract field name from json tag (handle "name,omitempty" case)
				if idx := len(jsonTag); idx > 0 {
					for j, c := range jsonTag {
						if c == ',' {
							idx = j
							break
						}
					}
					fieldName = jsonTag[:idx]
				}
			}

			fieldPath := fieldName
			if path != "" {
				fieldPath = path + "." + fieldName
			}

			if err := validateValue(field, fieldPath, true); err != nil {
				return err
			}
		}

	case reflect.Slice, reflect.Array:
		for i := 0; i < val.Len(); i++ {
			if err := validateValue(val.Index(i), fmt.Sprintf("%s[%d]", path, i), true); err != nil {
				return err
			}
		}

	case reflect.Map:
		iter := val.MapRange()
		for iter.Next() {
			if err := validateValue(iter.Value(), fmt.Sprintf("%s[%v]", path, iter.Key().Interface()), true); err != nil {
				return err
			}
		}
	}

	return nil
}

// handleValidationError converts errors to ValidationError slice
func handleValidationError(err error) []ValidationError {
	validationErrors := []ValidationError{}

	// Check for field-specific error from nested validation
	var fieldErr *FieldError
	if errors.As(err, &fieldErr) {
		// Check if the underlying error is also a FieldError (user-created with NewFieldError)
		var innerFieldErr *FieldError
		if errors.As(fieldErr.Err, &innerFieldErr) {
			// Combine paths: outer.inner
			combinedPath := innerFieldErr.Field
			if fieldErr.Field != "" && innerFieldErr.Field != "" {
				combinedPath = fieldErr.Field + "." + innerFieldErr.Field
			} else if fieldErr.Field != "" {
				combinedPath = fieldErr.Field
			}

			// Use "custom" for empty combined path
			if combinedPath == "" {
				combinedPath = "custom"
			}

			validationErrors = append(validationErrors, ValidationError{
				Field:   combinedPath,
				Message: innerFieldErr.Err.Error(),
			})
			return validationErrors
		}

		// Check if the underlying error is validator.ValidationErrors
		var verr validator.ValidationErrors
		if errors.As(fieldErr.Err, &verr) {
			for _, f := range verr {
				fieldPath := f.Field()
				if fieldErr.Field != "" {
					fieldPath = fieldErr.Field + "." + f.Field()
				}
				validationErrors = append(validationErrors, ValidationError{
					Field:   fieldPath,
					Message: fmt.Sprintf(fieldErrMsg, f.Tag()),
				})
			}
		} else {
			// Use "custom" for empty field path (top-level validation)
			fieldName := fieldErr.Field
			if fieldName == "" {
				fieldName = "custom"
			}
			validationErrors = append(validationErrors, ValidationError{
				Field:   fieldName,
				Message: fieldErr.Err.Error(),
			})
		}
		return validationErrors
	}

	// Check for validator.ValidationErrors at top level
	var verr validator.ValidationErrors
	if errors.As(err, &verr) {
		for _, f := range verr {
			validationErrors = append(validationErrors, ValidationError{
				Field:   f.Field(),
				Message: fmt.Sprintf(fieldErrMsg, f.Tag()),
			})
		}
	} else {
		validationErrors = append(validationErrors, ValidationError{
			Field:   "custom",
			Message: err.Error(),
		})
	}

	return validationErrors
}

// FieldValidationError builds and sends a validation error response for a single field
func FieldValidationError(c *gin.Context, field string, message string) {
	response.ValidationError(c, []ValidationError{{
		Field:   field,
		Message: message,
	}})
}

// contextMaxJSONBodySize is the context key for the limit set by MaxJSONBodySize
const contextMaxJSONBodySize = "blueprintMaxJSONBodySize"

// MaxJSONBodySize returns a middleware that sets the request body size limit of ValidateJSON, in bytes, for the routes
// it is added to. A negative size disables the limit, zero selects DefaultMaxJSONBodySize. The last one added applies.
func MaxJSONBodySize(size int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(contextMaxJSONBodySize, size)
		c.Next()
	}
}

// limitJSONBody applies the body size limit of the request
func limitJSONBody(c *gin.Context) {
	size := c.GetInt64(contextMaxJSONBodySize)
	if size == 0 {
		size = DefaultMaxJSONBodySize
	}
	if size > 0 && c.Request.Body != nil {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, size)
	}
}

// ValidateJSON validates an incoming JSON request against a struct with validation tags
// It performs two-stage validation:
// 1. Binding validation using `binding` tags
// 2. Recursive custom validation for structs implementing Validator interface
//
// Error responses include full field paths for nested structures (e.g., "address.zip_code")
//
// Example usage:
//
//	type Address struct {
//	    Street  string `json:"street" binding:"required"`
//	    ZipCode string `json:"zip_code" binding:"required,len=5"`
//	}
//
//	func (a *Address) Validate() error {
//	    if a.ZipCode == "00000" {
//	        return NewFieldError("zip_code", "invalid zip code")
//	    }
//	    return nil
//	}
//
//	type LoginRequest struct {
//	    Username string  `json:"username" binding:"required,email"`
//	    Password string  `json:"password" binding:"required,min=8,max=32,securepassword"`
//	    Address  Address `json:"address" binding:"required"`
//	}
//
//	func (r *LoginRequest) Validate() error {
//	    if r.Username == "admin" && len(r.Password) < 12 {
//	        // Using NewFieldError for field-specific errors
//	        return NewFieldError("password", "admin password must be at least 12 characters")
//	    }
//	    // Or return generic error for top-level validation
//	    return nil
//	}
//
//	// Error response examples:
//	// Field-specific: {"errors": [{"field": "password", "message": "admin password must be at least 12 characters"}]}
//	// Nested field: {"errors": [{"field": "address.zip_code", "message": "invalid zip code"}]}
//	// Generic: {"errors": [{"field": "custom", "message": "validation failed"}]}
//
//	func LoginHandler(c *gin.Context) {
//	    var req LoginRequest
//	    if !ValidateJSON(c, &req) {
//	        return // Validation failed and error response already sent
//	    }
//	    // Continue with valid request
//	}
func ValidateJSON(c *gin.Context, obj interface{}) bool {
	registerValidators()

	// Stage 1: Binding validation using `binding` tags
	limitJSONBody(c)
	if err := c.ShouldBindJSON(obj); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			response.Http413(c)
			return false
		}
		var validationErrors []ValidationError

		// Check if it's validator.ValidationErrors
		var verr validator.ValidationErrors
		if errors.As(err, &verr) {
			validationErrors = handleValidationError(err)
		} else {
			// Handle other binding errors (JSON unmarshal, type conversion, etc.)
			validationErrors = []ValidationError{{
				Field:   "body",
				Message: err.Error(),
			}}
		}

		response.ValidationError(c, validationErrors)
		return false
	}

	// Stage 2: Recursive custom validation
	if err := validateNested(obj, ""); err != nil {
		response.ValidationError(c, handleValidationError(err))
		return false
	}

	return true
}

// ValidateQuery validates URL query parameters against a struct with validation tags
// It performs two-stage validation:
// 1. Binding validation using `binding` tags
// 2. Recursive custom validation for structs implementing Validator interface
//
// # Error responses include full field paths for nested structures
//
// Example usage:
//
//	type SearchRequest struct {
//	    Query    string `form:"q" binding:"required,min=3"`
//	    Page     int    `form:"page" binding:"min=1"`
//	    PageSize int    `form:"page_size" binding:"min=10,max=100"`
//	}
//
//	func (s *SearchRequest) Validate() error {
//	    if s.Page > 1000 {
//	        return NewFieldError("page", "maximum page number is 1000")
//	    }
//	    return nil
//	}
//
//	func SearchHandler(c *gin.Context) {
//	    var req SearchRequest
//	    if !ValidateQuery(c, &req) {
//	        return // Validation failed and error response already sent
//	    }
//	    // Continue with valid request
//	}
func ValidateQuery(c *gin.Context, obj interface{}) bool {
	registerValidators()

	// Stage 1: Binding validation using `binding` tags
	if err := c.ShouldBindQuery(obj); err != nil {
		var validationErrors []ValidationError

		// Check if it's validator.ValidationErrors
		var verr validator.ValidationErrors
		if errors.As(err, &verr) {
			validationErrors = handleValidationError(err)
		} else {
			// Handle other binding errors (type conversion, etc.)
			// Use "-" for backward compatibility with previous implementation
			validationErrors = []ValidationError{{
				Field:   "-",
				Message: err.Error(),
			}}
		}

		response.ValidationError(c, validationErrors)
		return false
	}

	// Stage 2: Recursive custom validation
	if err := validateNested(obj, ""); err != nil {
		response.ValidationError(c, handleValidationError(err))
		return false
	}

	return true
}

