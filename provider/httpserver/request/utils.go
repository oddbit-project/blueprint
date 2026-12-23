// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package request

import (
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	HeaderAccept      = "Accept"
	HeaderContentType = "Content-Type"

	ContentTypeHtml   = "text/html"
	ContentTypeJson   = "application/json"
	ContentTypeBinary = "application/octet-stream"
)

// IsJSONRequest returns true if request is a JSON request
func IsJSONRequest(ctx *gin.Context) bool {
	return strings.Contains(ctx.Request.Header.Get(HeaderAccept), ContentTypeJson) ||
		strings.Contains(ctx.Request.Header.Get(HeaderContentType), ContentTypeJson)
}

// RemoveMultipartFiles deletes the temporary files of the multipart form of the request, if there is one. net/http only
// deletes them if the form was parsed on the request it created, which is not the case if a middleware replaced
// c.Request, nor with HTTP/2. Call it with defer, before c.Next(). A form parsed on a copy of c.Request is not found
func RemoveMultipartFiles(c *gin.Context) {
	if c.Request.MultipartForm != nil {
		_ = c.Request.MultipartForm.RemoveAll()
	}
}
