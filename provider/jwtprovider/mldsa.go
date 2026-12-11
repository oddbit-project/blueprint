// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package jwtprovider

import (
	"crypto/mldsa"
	"fmt"

	"github.com/golang-jwt/jwt/v5"
)

// SigningMethodMLDSA implements jwt.SigningMethod for ML-DSA (FIPS 204) as specified for JOSE by
// RFC 9964: pure ML-DSA with an empty context string, hedged signing.
type SigningMethodMLDSA struct {
	name   string
	params mldsa.Parameters
}

var (
	SigningMethodMLDSA44 = &SigningMethodMLDSA{name: MLDSA44, params: mldsa.MLDSA44()}
	SigningMethodMLDSA65 = &SigningMethodMLDSA{name: MLDSA65, params: mldsa.MLDSA65()}
	SigningMethodMLDSA87 = &SigningMethodMLDSA{name: MLDSA87, params: mldsa.MLDSA87()}
)

func init() {
	for _, m := range []*SigningMethodMLDSA{SigningMethodMLDSA44, SigningMethodMLDSA65, SigningMethodMLDSA87} {
		jwt.RegisterSigningMethod(m.Alg(), func() jwt.SigningMethod { return m })
	}
}

// Alg returns the JOSE alg value
func (m *SigningMethodMLDSA) Alg() string {
	return m.name
}

// Sign signs signingString with an *mldsa.PrivateKey of the method's parameter set
func (m *SigningMethodMLDSA) Sign(signingString string, key any) ([]byte, error) {
	priv, ok := key.(*mldsa.PrivateKey)
	if !ok {
		return nil, jwt.ErrInvalidKeyType
	}
	if priv == nil {
		return nil, jwt.ErrInvalidKey
	}
	if priv.PublicKey().Parameters() != m.params {
		return nil, jwt.ErrInvalidKey
	}
	return priv.Sign(nil, []byte(signingString), nil)
}

// Verify verifies sig over signingString with an *mldsa.PublicKey of the method's parameter set
func (m *SigningMethodMLDSA) Verify(signingString string, sig []byte, key any) error {
	pub, ok := key.(*mldsa.PublicKey)
	if !ok {
		return jwt.ErrInvalidKeyType
	}
	if pub == nil {
		return jwt.ErrInvalidKey
	}
	if pub.Parameters() != m.params {
		return jwt.ErrInvalidKey
	}
	if err := mldsa.Verify(pub, []byte(signingString), sig, nil); err != nil {
		return fmt.Errorf("%w: %v", jwt.ErrSignatureInvalid, err)
	}
	return nil
}
