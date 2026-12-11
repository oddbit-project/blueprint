// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package jwtprovider

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rsa"
	"crypto/x509"
	"fmt"
	"github.com/golang-jwt/jwt/v5"
	"github.com/oddbit-project/blueprint/crypt/secure"
	"github.com/oddbit-project/blueprint/utils"
	"time"
)

const (
	DefaultTTL      = time.Second * 86400 // 1 day
	DefaultIssuer   = "blueprint"
	DefaultAudience = "api"

	// common JWT signing algorithms
	HS256 = "HS256"
	HS384 = "HS384"
	HS512 = "HS512"
	RS256 = "RS256"
	RS384 = "RS384"
	RS512 = "RS512"
	ES256 = "ES256"
	ES384 = "ES384"
	ES512 = "ES512"
	EdDSA = "EdDSA"

	MLDSA44 = "ML-DSA-44"
	MLDSA65 = "ML-DSA-65"
	MLDSA87 = "ML-DSA-87"

	ErrSigningKeyRequired    = utils.Error("signing key is required")
	ErrPrivateKeyRequired    = utils.Error("private key is required")
	ErrPublicKeyRequired     = utils.Error("public key is required")
	ErrInvalidPrivateKey     = utils.Error("invalid private key format")
	ErrInvalidPrivateKeyType = utils.Error("invalid private key type")
	ErrInvalidPublicKey      = utils.Error("invalid public key format")
	ErrInvalidPublicKeyType  = utils.Error("invalid public key type")
	ErrInvalidDuration       = utils.Error("invalid expirationSeconds value")
	ErrInvalidMaxTokenSize   = utils.Error("invalid maxTokenSize")
	ErrWeakKey               = utils.Error("key is shorter than the minimum for the signing algorithm")
	ErrKeyAlgorithmMismatch  = utils.Error("key does not match the signing algorithm")
	ErrKeyPairMismatch       = utils.Error("private key does not match public key")

	ErrSigningKeyUnavailable        = utils.Error("provider is verify-only: no signing key")
	ErrPrivateKeyNotAllowed         = utils.Error("private key must not be set on a verify-only config")
	ErrVerifyOnlyRequiresAsymmetric = utils.Error("verify-only requires an asymmetric signing algorithm")
)

// MinRSAKeyBits is the minimum RSA modulus size accepted unless AllowWeakKeys is set
const MinRSAKeyBits = 2048

// JWTConfig holds configuration for JWT tokens
type JWTConfig struct {
	CfgSigningKey     *secure.DefaultCredentialConfig `json:"signingKey,omitempty"`   // SigningKey is the key used to sign JWT tokens
	CfgPrivateKey     *secure.KeyConfig               `json:"privateKey,omitempty"`   // PKCS#8 private key for asymmetric algorithms (RSA, ECDSA, EdDSA, ML-DSA)
	CfgPublicKey      *secure.KeyConfig               `json:"publicKey,omitempty"`    // PEM PKIX public key for asymmetric algorithms (RSA, ECDSA, EdDSA, ML-DSA)
	SigningAlgorithm  string                          `json:"signingAlgorithm"`       // SigningAlgorithm: HS256/HS384/HS512, RS256/RS384/RS512, ES256/ES384/ES512, EdDSA, ML-DSA-44/ML-DSA-65/ML-DSA-87
	ExpirationSeconds int                             `json:"expirationSeconds"`      // ExpirationSeconds
	Issuer            string                          `json:"issuer"`                 // Issuer is the issuer of the token
	Audience          string                          `json:"audience"`               // Audience is the audience of the token
	KeyID             string                          `json:"keyID"`                  // KeyID for JWKS support
	MaxTokenSize      int                             `json:"maxTokenSize,omitempty"` // Max token size
	// Enhanced validation flags
	RequireIssuer   bool `json:"requireIssuer"`   // Mandatory issuer validation
	RequireAudience bool `json:"requireAudience"` // Mandatory audience validation
	AllowWeakKeys   bool `json:"allowWeakKeys"`   // Skip the HMAC and RSA minimum key sizes (not recommended)
	VerifyOnly      bool `json:"verifyOnly"`      // Public key only: ParseToken works, GenerateToken and Refresh return ErrSigningKeyUnavailable

	// User token tracking
	TrackUserTokens bool `json:"trackUserTokens"`           // Enable user token tracking
	MaxUserSessions int  `json:"maxUserSessions,omitempty"` // Maximum concurrent sessions per user (0 = unlimited)

	// internal vars
	signingMethod jwt.SigningMethod // signingMethod is the method used to sign the token; filled on Validate()
	expiration    time.Duration     // expiration is the expiration time for tokens; filled on Validate()
	signingKey    secure.Secret
	privateKey    secure.Secret
	publicKey     secure.Secret
	validated     bool // true if config was initialized
	// JWKS configuration
	//JWKSConfig *JWKSConfig `json:"jwksConfig,omitempty"` // JWKS endpoint configuration
}

// NewJWTConfig returns a default JWT configuration
func NewJWTConfig() *JWTConfig {
	return &JWTConfig{
		CfgSigningKey:     nil,
		CfgPrivateKey:     nil,
		CfgPublicKey:      nil,
		SigningAlgorithm:  HS256,
		signingMethod:     nil,
		ExpirationSeconds: int(DefaultTTL.Seconds()),
		expiration:        DefaultTTL,
		Issuer:            DefaultIssuer,
		Audience:          DefaultAudience,
		KeyID:             "default",
		RequireIssuer:     true, // Enable by default for security
		RequireAudience:   true, // Enable by default for security
		TrackUserTokens:   false,
		MaxUserSessions:   0, // Unlimited by default
		signingKey:        nil,
		privateKey:        nil,
		publicKey:         nil,
		validated:         false,
		MaxTokenSize:      MaxJWTLength,
	}
}

// NewJWTConfigWithKey default JWT config using a pre-defined key
func NewJWTConfigWithKey(key []byte) (*JWTConfig, error) {
	cfg := NewJWTConfig()
	var err error
	cfg.signingKey, err = secure.NewCredential(key, secure.RandomKey32(), false)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

// requireSigningKey prepares internal signingKey
func (c *JWTConfig) requireSigningKey() error {
	if c.CfgSigningKey == nil && c.signingKey == nil {
		return ErrSigningKeyRequired
	}
	// if CfgSigningKey is set, override signingKey
	if c.CfgSigningKey != nil {
		if c.CfgSigningKey.IsEmpty() {
			return ErrSigningKeyRequired
		}
		var err error
		c.signingKey, err = secure.CredentialFromConfig(c.CfgSigningKey, secure.RandomKey32(), false)
		if err != nil {
			return err
		}
	}
	return nil
}

// requireRSA prepares internal public and private RSA key
func (c *JWTConfig) requireRSA() error {
	// private key
	if c.CfgPrivateKey == nil && c.privateKey == nil {
		return ErrPrivateKeyRequired
	}

	// if CfgPrivateKey is set, override privateKey
	if c.CfgPrivateKey != nil {
		if c.CfgPrivateKey.IsEmpty() {
			return ErrPrivateKeyRequired
		}

		data, err := c.CfgPrivateKey.Fetch()
		if err != nil {
			return err
		}
		key, err := decodePrivateRSA([]byte(data))
		if err != nil {
			return err
		}
		c.privateKey, err = secure.NewCredential(key, secure.RandomKey32(), false)
		if err != nil {
			return err
		}
	}

	// public key
	if c.CfgPublicKey == nil && c.publicKey == nil {
		return ErrPublicKeyRequired
	}

	// if CfgPublicKey is set, override publicKey
	if c.CfgPublicKey != nil {
		if c.CfgPublicKey.IsEmpty() {
			return ErrPublicKeyRequired
		}

		data, err := c.CfgPublicKey.Fetch()
		if err != nil {
			return err
		}
		// process cert
		key, err := decodePublicRSA([]byte(data))
		if err != nil {
			return err
		}
		c.publicKey, err = secure.NewCredential(key, secure.RandomKey32(), false)
		if err != nil {
			return err
		}
	}

	return nil
}

// requireMLDSA prepares internal public and private ML-DSA key
func (c *JWTConfig) requireMLDSA() error {
	// private key
	if c.CfgPrivateKey == nil && c.privateKey == nil {
		return ErrPrivateKeyRequired
	}

	// if CfgPrivateKey is set, override privateKey
	if c.CfgPrivateKey != nil {
		if c.CfgPrivateKey.IsEmpty() {
			return ErrPrivateKeyRequired
		}

		data, err := c.CfgPrivateKey.Fetch()
		if err != nil {
			return err
		}
		key, err := decodePrivateMLDSA([]byte(data))
		if err != nil {
			return err
		}
		c.privateKey, err = secure.NewCredential(key, secure.RandomKey32(), false)
		if err != nil {
			return err
		}
	}

	// public key
	if c.CfgPublicKey == nil && c.publicKey == nil {
		return ErrPublicKeyRequired
	}

	// if CfgPublicKey is set, override publicKey
	if c.CfgPublicKey != nil {
		if c.CfgPublicKey.IsEmpty() {
			return ErrPublicKeyRequired
		}

		data, err := c.CfgPublicKey.Fetch()
		if err != nil {
			return err
		}
		// process cert
		key, err := decodePublicMLDSA([]byte(data))
		if err != nil {
			return err
		}
		c.publicKey, err = secure.NewCredential(key, secure.RandomKey32(), false)
		if err != nil {
			return err
		}
	}

	return nil
}

// requirePublicKeyOnly prepares the internal public key of a verify-only config; it never touches the
// private key derivation branches
func (c *JWTConfig) requirePublicKeyOnly(decode func([]byte) ([]byte, error)) error {
	// a non-nil but empty CfgPrivateKey counts as unset here, unlike in requireRSA, because JSON-decoded configs often materialise empty structs
	if c.privateKey != nil || (c.CfgPrivateKey != nil && !c.CfgPrivateKey.IsEmpty()) {
		return ErrPrivateKeyNotAllowed
	}

	if (c.CfgPublicKey == nil && c.publicKey == nil) || (c.CfgPublicKey != nil && c.CfgPublicKey.IsEmpty()) {
		return ErrPublicKeyRequired
	}

	if c.CfgPublicKey != nil {
		data, err := c.CfgPublicKey.Fetch()
		if err != nil {
			return err
		}
		key, err := decode([]byte(data))
		if err != nil {
			return err
		}
		c.publicKey, err = secure.NewCredential(key, secure.RandomKey32(), false)
		if err != nil {
			return err
		}
	}

	return nil
}

// requireECDSA prepares internal public and private ECDSA key
func (c *JWTConfig) requireECDSA() error {
	// private key
	if c.CfgPrivateKey == nil && c.privateKey == nil {
		return ErrPrivateKeyRequired
	}

	// if CfgPrivateKey is set, override privateKey
	if c.CfgPrivateKey != nil {
		if c.CfgPrivateKey.IsEmpty() {
			return ErrPrivateKeyRequired
		}

		data, err := c.CfgPrivateKey.Fetch()
		if err != nil {
			return err
		}
		key, err := decodePrivateECDSA([]byte(data))
		if err != nil {
			return err
		}
		c.privateKey, err = secure.NewCredential(key, secure.RandomKey32(), false)
		if err != nil {
			return err
		}
	}

	// public key
	if c.CfgPublicKey == nil && c.publicKey == nil {
		// On ECDSA, if no public key present, we can derive public key from private key
		key, err := c.privateKey.GetBytes()
		if err != nil {
			return err
		}
		privateCert, err := x509.ParsePKCS8PrivateKey(key)
		if err != nil {
			return err
		}

		data, err := x509.MarshalPKIXPublicKey(&privateCert.(*ecdsa.PrivateKey).PublicKey)
		if err != nil {
			return err
		}
		c.publicKey, err = secure.NewCredential(data, secure.RandomKey32(), false)
		return err
	}

	// if CfgPublicKey is set, override publicKey
	if c.CfgPublicKey != nil {
		if c.CfgPublicKey.IsEmpty() {
			return ErrPublicKeyRequired
		}

		data, err := c.CfgPublicKey.Fetch()
		if err != nil {
			return err
		}
		// process cert
		key, err := decodePublicECDSA([]byte(data))
		if err != nil {
			return err
		}
		c.publicKey, err = secure.NewCredential(key, secure.RandomKey32(), false)
		if err != nil {
			return err
		}
	}

	return nil
}

// requireEdDSA prepares internal public and private EdDSA key
func (c *JWTConfig) requireEdDSA() error {
	// private key
	if c.CfgPrivateKey == nil && c.privateKey == nil {
		return ErrPrivateKeyRequired
	}

	// if CfgPrivateKey is set, override privateKey
	if c.CfgPrivateKey != nil {
		if c.CfgPrivateKey.IsEmpty() {
			return ErrPrivateKeyRequired
		}

		data, err := c.CfgPrivateKey.Fetch()
		if err != nil {
			return err
		}
		key, err := decodePrivateEdDSA([]byte(data))
		if err != nil {
			return err
		}
		c.privateKey, err = secure.NewCredential(key, secure.RandomKey32(), false)
		if err != nil {
			return err
		}
	}

	// public key
	if c.CfgPublicKey == nil && c.publicKey == nil {
		// On EdDSA, if no public key present, we can derive public key from private key
		key, err := c.privateKey.GetBytes()
		if err != nil {
			return err
		}
		c.publicKey, err = secure.NewCredential(key[32:], secure.RandomKey32(), false)
		return err
	}

	// if CfgPublicKey is set, override publicKey
	if c.CfgPublicKey != nil {
		if c.CfgPublicKey.IsEmpty() {
			return ErrPublicKeyRequired
		}

		data, err := c.CfgPublicKey.Fetch()
		if err != nil {
			return err
		}
		// process cert
		key, err := decodePublicEdDSA([]byte(data))
		if err != nil {
			return err
		}
		c.publicKey, err = secure.NewCredential(key, secure.RandomKey32(), false)
		if err != nil {
			return err
		}
	}

	return nil
}

// Validate the JWT configuration and assemble internal fields
func (c *JWTConfig) Validate() error {
	if c.validated {
		return nil
	}

	// Get signing method
	c.signingMethod = jwt.GetSigningMethod(c.SigningAlgorithm)
	if c.signingMethod == nil {
		return ErrInvalidSigningAlgorithm
	}

	// ParseToken keys based on algorithm type
	switch c.SigningAlgorithm {
	case HS256, HS384, HS512:
		if c.VerifyOnly {
			return ErrVerifyOnlyRequiresAsymmetric
		}
		// HMAC algorithms require signing key
		if err := c.requireSigningKey(); err != nil {
			return err
		}

	case RS256, RS384, RS512:
		// RSA algorithms require private key for signing, public key for verification
		if c.VerifyOnly {
			if err := c.requirePublicKeyOnly(decodePublicRSA); err != nil {
				return err
			}
		} else if err := c.requireRSA(); err != nil {
			return err
		}

	case ES256, ES384, ES512:
		// ECDSA algorithms require private key for signing, public key for verification
		if c.VerifyOnly {
			if err := c.requirePublicKeyOnly(decodePublicECDSA); err != nil {
				return err
			}
		} else if err := c.requireECDSA(); err != nil {
			return err
		}

	case EdDSA:
		// ECDSA algorithms require private key for signing, public key for verification
		if c.VerifyOnly {
			if err := c.requirePublicKeyOnly(decodePublicEdDSA); err != nil {
				return err
			}
		} else if err := c.requireEdDSA(); err != nil {
			return err
		}

	case MLDSA44, MLDSA65, MLDSA87:
		// ML-DSA algorithms require private key for signing, public key for verification
		if c.VerifyOnly {
			if err := c.requirePublicKeyOnly(decodePublicMLDSA); err != nil {
				return err
			}
		} else if err := c.requireMLDSA(); err != nil {
			return err
		}
	default:
		return ErrInvalidSigningAlgorithm
	}

	if err := c.checkKeyMaterial(); err != nil {
		return err
	}

	if c.MaxTokenSize < 0 {
		return ErrInvalidMaxTokenSize
	}
	if c.MaxTokenSize == 0 {
		c.MaxTokenSize = MaxJWTLength
	}
	if c.ExpirationSeconds <= 0 {
		return ErrInvalidDuration
	}
	c.expiration = time.Second * time.Duration(c.ExpirationSeconds)
	c.validated = true

	return nil
}

// checkKeyMaterial enforces key size minimums, curve match and private/public pair consistency
func (c *JWTConfig) checkKeyMaterial() error {
	switch c.SigningAlgorithm {
	case HS256, HS384, HS512:
		if c.AllowWeakKeys {
			return nil
		}
		key, err := c.signingKey.GetBytes()
		if err != nil {
			return err
		}
		min := map[string]int{HS256: 32, HS384: 48, HS512: 64}[c.SigningAlgorithm]
		if len(key) < min {
			return fmt.Errorf("%w: %s requires at least %d bytes, got %d", ErrWeakKey, c.SigningAlgorithm, min, len(key))
		}
	case RS256, RS384, RS512:
		pub, err := c.checkKeyPair()
		if err != nil {
			return err
		}
		rsaPub, ok := pub.(*rsa.PublicKey)
		if !ok {
			return ErrInvalidPublicKeyType
		}
		if !c.AllowWeakKeys && rsaPub.N.BitLen() < MinRSAKeyBits {
			return fmt.Errorf("%w: %s requires at least %d bits, got %d", ErrWeakKey, c.SigningAlgorithm, MinRSAKeyBits, rsaPub.N.BitLen())
		}
	case ES256, ES384, ES512:
		pub, err := c.checkKeyPair()
		if err != nil {
			return err
		}
		ecPub, ok := pub.(*ecdsa.PublicKey)
		if !ok {
			return ErrInvalidPublicKeyType
		}
		want := map[string]string{ES256: "P-256", ES384: "P-384", ES512: "P-521"}[c.SigningAlgorithm]
		if got := ecPub.Curve.Params().Name; got != want {
			return fmt.Errorf("%w: %s requires curve %s, got %s", ErrKeyAlgorithmMismatch, c.SigningAlgorithm, want, got)
		}
	case MLDSA44, MLDSA65, MLDSA87:
		pub, err := c.checkKeyPair()
		if err != nil {
			return err
		}
		mlPub, ok := pub.(*mldsa.PublicKey)
		if !ok {
			return ErrInvalidPublicKeyType
		}
		want := map[string]mldsa.Parameters{MLDSA44: mldsa.MLDSA44(), MLDSA65: mldsa.MLDSA65(), MLDSA87: mldsa.MLDSA87()}[c.SigningAlgorithm]
		if mlPub.Parameters() != want {
			return fmt.Errorf("%w: %s requires an %s key", ErrKeyAlgorithmMismatch, c.SigningAlgorithm, c.SigningAlgorithm)
		}
	case EdDSA:
		if c.privateKey == nil {
			return nil
		}
		priv, err := c.privateKey.GetBytes()
		if err != nil {
			return err
		}
		pub, err := c.publicKey.GetBytes()
		if err != nil {
			return err
		}
		if len(priv) != ed25519.PrivateKeySize {
			return ErrInvalidPrivateKey
		}
		if !ed25519.PrivateKey(priv).Public().(ed25519.PublicKey).Equal(ed25519.PublicKey(pub)) {
			return ErrKeyPairMismatch
		}
	}
	return nil
}

// checkKeyPair verifies the RSA/ECDSA private key belongs to the public key and returns the public key
func (c *JWTConfig) checkKeyPair() (crypto.PublicKey, error) {
	var privDER []byte
	var err error
	// verify-only configs have no private key to compare against
	if c.privateKey != nil {
		privDER, err = c.privateKey.GetBytes()
		if err != nil {
			return nil, err
		}
	}
	pubDER, err := c.publicKey.GetBytes()
	if err != nil {
		return nil, err
	}
	var privKey any
	if c.privateKey != nil {
		privKey, err = x509.ParsePKCS8PrivateKey(privDER)
		if err != nil {
			return nil, ErrInvalidPrivateKey
		}
	}
	pub, err := x509.ParsePKIXPublicKey(pubDER)
	if err != nil {
		return nil, ErrInvalidPublicKey
	}
	if c.privateKey == nil {
		return pub, nil
	}
	signer, ok := privKey.(crypto.Signer)
	if !ok {
		return nil, ErrInvalidPrivateKeyType
	}
	eq, ok := signer.Public().(interface{ Equal(crypto.PublicKey) bool })
	if !ok {
		return nil, ErrInvalidPublicKeyType
	}
	if !eq.Equal(pub) {
		return nil, ErrKeyPairMismatch
	}
	return pub, nil
}
