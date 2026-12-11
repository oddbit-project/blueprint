// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package jwtprovider

import (
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/oddbit-project/blueprint/crypt/secure"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func generateMLDSAKeyPair(t *testing.T, p mldsa.Parameters) (privateKeyPEM, publicKeyPEM []byte) {
	t.Helper()
	priv, err := mldsa.GenerateKey(p)
	require.NoError(t, err)

	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	require.NoError(t, err)
	privateKeyPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})

	pubDER, err := x509.MarshalPKIXPublicKey(priv.PublicKey())
	require.NoError(t, err)
	publicKeyPEM = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	return privateKeyPEM, publicKeyPEM
}

func mldsaConfig(alg string, priv, pub []byte) *JWTConfig {
	cfg := NewJWTConfig()
	cfg.SigningAlgorithm = alg
	if priv != nil {
		cfg.CfgPrivateKey = &secure.KeyConfig{Key: string(priv)}
	}
	if pub != nil {
		cfg.CfgPublicKey = &secure.KeyConfig{Key: string(pub)}
	}
	return cfg
}

func mldsaProvider(t *testing.T, alg string, priv, pub []byte) JWTProvider {
	t.Helper()
	p, err := NewProvider(mldsaConfig(alg, priv, pub))
	require.NoError(t, err)
	return p
}

var mldsaSets = []struct {
	alg    string
	params mldsa.Parameters
}{
	{MLDSA44, mldsa.MLDSA44()},
	{MLDSA65, mldsa.MLDSA65()},
	{MLDSA87, mldsa.MLDSA87()},
}

func TestMLDSA_GenerateAndParse(t *testing.T) {
	for _, set := range mldsaSets {
		t.Run(set.alg, func(t *testing.T) {
			priv, pub := generateMLDSAKeyPair(t, set.params)
			p := mldsaProvider(t, set.alg, priv, pub)

			tok, err := p.GenerateToken("user-1", map[string]any{"k": "v"})
			require.NoError(t, err)

			claims, err := p.ParseToken(tok)
			require.NoError(t, err)
			assert.Equal(t, "user-1", claims.Subject)
			assert.Equal(t, "v", claims.Data["k"])
		})
	}
}

func TestMLDSA_SignatureIsPureEmptyContext(t *testing.T) {
	priv, pub := generateMLDSAKeyPair(t, mldsa.MLDSA65())
	p := mldsaProvider(t, MLDSA65, priv, pub)
	tok, err := p.GenerateToken("user-1", nil)
	require.NoError(t, err)

	parts := strings.Split(tok, ".")
	require.Len(t, parts, 3)
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	require.NoError(t, err)

	block, _ := pem.Decode(pub)
	require.NotNil(t, block)
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	require.NoError(t, err)
	pk, ok := parsed.(*mldsa.PublicKey)
	require.True(t, ok)

	input := []byte(parts[0] + "." + parts[1])
	assert.NoError(t, mldsa.Verify(pk, input, sig, nil))

	// control: a changed signing input must fail
	tampered := append([]byte{}, input...)
	tampered[len(tampered)-1] ^= 0x01
	assert.Error(t, mldsa.Verify(pk, tampered, sig, nil))
}

func TestMLDSA_SigningMethodRejectsWrongParameters(t *testing.T) {
	priv44, err := mldsa.GenerateKey(mldsa.MLDSA44())
	require.NoError(t, err)
	input := "header.payload"
	sig44, err := priv44.Sign(nil, []byte(input), nil)
	require.NoError(t, err)
	// the foreign signature is valid for its own key
	require.NoError(t, mldsa.Verify(priv44.PublicKey(), []byte(input), sig44, nil))

	err = SigningMethodMLDSA65.Verify(input, sig44, priv44.PublicKey())
	assert.ErrorIs(t, err, jwt.ErrInvalidKey)

	_, err = SigningMethodMLDSA65.Sign(input, priv44)
	assert.ErrorIs(t, err, jwt.ErrInvalidKey)

	// wrong key types and typed nils
	assert.ErrorIs(t, SigningMethodMLDSA65.Verify(input, sig44, "nope"), jwt.ErrInvalidKeyType)
	_, err = SigningMethodMLDSA65.Sign(input, "nope")
	assert.ErrorIs(t, err, jwt.ErrInvalidKeyType)
	assert.ErrorIs(t, SigningMethodMLDSA65.Verify(input, sig44, (*mldsa.PublicKey)(nil)), jwt.ErrInvalidKey)
	_, err = SigningMethodMLDSA65.Sign(input, (*mldsa.PrivateKey)(nil))
	assert.ErrorIs(t, err, jwt.ErrInvalidKey)
}

func TestMLDSA_CrossParameterTokenRejected(t *testing.T) {
	priv44, pub44 := generateMLDSAKeyPair(t, mldsa.MLDSA44())
	priv65, pub65 := generateMLDSAKeyPair(t, mldsa.MLDSA65())
	p44 := mldsaProvider(t, MLDSA44, priv44, pub44)
	p65 := mldsaProvider(t, MLDSA65, priv65, pub65)

	tok, err := p44.GenerateToken("user-1", nil)
	require.NoError(t, err)
	_, err = p65.ParseToken(tok)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestMLDSA_TamperedTokenRejected(t *testing.T) {
	priv, pub := generateMLDSAKeyPair(t, mldsa.MLDSA65())
	p := mldsaProvider(t, MLDSA65, priv, pub)
	tok, err := p.GenerateToken("user-1", nil)
	require.NoError(t, err)
	parts := strings.Split(tok, ".")
	require.Len(t, parts, 3)
	_, err = p.ParseToken(tok)
	require.NoError(t, err)

	t.Run("flipped signature bit", func(t *testing.T) {
		sig, err := base64.RawURLEncoding.DecodeString(parts[2])
		require.NoError(t, err)
		sig[0] ^= 0x01
		bad := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(sig)
		_, err = p.ParseToken(bad)
		assert.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("substituted payload", func(t *testing.T) {
		raw, err := base64.RawURLEncoding.DecodeString(parts[1])
		require.NoError(t, err)
		var claims map[string]any
		require.NoError(t, json.Unmarshal(raw, &claims))
		claims["sub"] = "attacker"
		raw, err = json.Marshal(claims)
		require.NoError(t, err)
		bad := parts[0] + "." + base64.RawURLEncoding.EncodeToString(raw) + "." + parts[2]
		_, err = p.ParseToken(bad)
		assert.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("different key of the same parameter set", func(t *testing.T) {
		otherPriv, otherPub := generateMLDSAKeyPair(t, mldsa.MLDSA65())
		other := mldsaProvider(t, MLDSA65, otherPriv, otherPub)
		foreign, err := other.GenerateToken("user-1", nil)
		require.NoError(t, err)
		_, err = p.ParseToken(foreign)
		assert.ErrorIs(t, err, ErrInvalidToken)
	})
}

func TestMLDSA_AlgorithmSubstitutionRejected(t *testing.T) {
	priv, pub := generateMLDSAKeyPair(t, mldsa.MLDSA65())
	p := mldsaProvider(t, MLDSA65, priv, pub)

	ecPriv, ecPub := generateECDSAKeyPairForCurve(t, elliptic.P256())
	esCfg := NewJWTConfig()
	esCfg.SigningAlgorithm = ES256
	esCfg.CfgPrivateKey = &secure.KeyConfig{Key: string(ecPriv)}
	esCfg.CfgPublicKey = &secure.KeyConfig{Key: string(ecPub)}
	es, err := NewProvider(esCfg)
	require.NoError(t, err)
	esTok, err := es.GenerateToken("user-1", nil)
	require.NoError(t, err)
	_, err = p.ParseToken(esTok)
	assert.ErrorIs(t, err, ErrInvalidToken)

	hsCfg := NewJWTConfig()
	hsCfg.SigningAlgorithm = HS256
	hsCfg.CfgSigningKey = &secure.DefaultCredentialConfig{Password: strings.Repeat("k", 32)}
	hs, err := NewProvider(hsCfg)
	require.NoError(t, err)
	hsTok, err := hs.GenerateToken("user-1", nil)
	require.NoError(t, err)
	_, err = p.ParseToken(hsTok)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestValidate_MLDSA(t *testing.T) {
	priv44, pub44 := generateMLDSAKeyPair(t, mldsa.MLDSA44())
	priv65, pub65 := generateMLDSAKeyPair(t, mldsa.MLDSA65())
	priv65b, pub65b := generateMLDSAKeyPair(t, mldsa.MLDSA65())
	_ = priv65b

	t.Run("valid", func(t *testing.T) {
		for _, set := range mldsaSets {
			priv, pub := generateMLDSAKeyPair(t, set.params)
			assert.NoError(t, mldsaConfig(set.alg, priv, pub).Validate(), set.alg)
		}
	})

	t.Run("wrong parameter set", func(t *testing.T) {
		err := mldsaConfig(MLDSA44, priv65, pub65).Validate()
		assert.ErrorIs(t, err, ErrKeyAlgorithmMismatch)
	})

	t.Run("pair mismatch", func(t *testing.T) {
		err := mldsaConfig(MLDSA65, priv65, pub65b).Validate()
		assert.ErrorIs(t, err, ErrKeyPairMismatch)
	})

	t.Run("ecdsa key", func(t *testing.T) {
		ecPriv, ecPub := generateECDSAKeyPairForCurve(t, elliptic.P256())
		err := mldsaConfig(MLDSA65, ecPriv, ecPub).Validate()
		assert.ErrorIs(t, err, ErrInvalidPrivateKeyType)
	})

	t.Run("missing public key", func(t *testing.T) {
		err := mldsaConfig(MLDSA65, priv65, nil).Validate()
		assert.ErrorIs(t, err, ErrPublicKeyRequired)
	})

	t.Run("verify-only", func(t *testing.T) {
		cfg := mldsaConfig(MLDSA65, nil, pub65)
		cfg.VerifyOnly = true
		require.NoError(t, cfg.Validate())

		signer := mldsaProvider(t, MLDSA65, priv65, pub65)
		tok, err := signer.GenerateToken("user-1", nil)
		require.NoError(t, err)

		verifier, err := NewProvider(cfg)
		require.NoError(t, err)
		claims, err := verifier.ParseToken(tok)
		require.NoError(t, err)
		assert.Equal(t, "user-1", claims.Subject)
	})

	t.Run("verify-only wrong parameter set", func(t *testing.T) {
		cfg := mldsaConfig(MLDSA65, nil, pub44)
		cfg.VerifyOnly = true
		assert.ErrorIs(t, cfg.Validate(), ErrKeyAlgorithmMismatch)
	})

	_ = priv44
}

func TestMLDSA_MaxTokenSizeHeadroom(t *testing.T) {
	priv, pub := generateMLDSAKeyPair(t, mldsa.MLDSA87())
	p := mldsaProvider(t, MLDSA87, priv, pub)

	tok, err := p.GenerateToken("user-1", map[string]any{"pad": strings.Repeat("x", 512)})
	require.NoError(t, err)
	_, err = p.ParseToken(tok)
	require.NoError(t, err)
	assert.Less(t, len(tok), MaxJWTLength)
}

// testdata/mldsa65-seed-and-expanded.pem is a throwaway test key written by OpenSSL's default
// (seed and expanded) format, not a secret.
func TestMLDSA_SeedAndExpandedKeyErrorIsDescriptive(t *testing.T) {
	data, err := os.ReadFile("testdata/mldsa65-seed-and-expanded.pem")
	require.NoError(t, err)

	_, err = decodePrivateMLDSA(data)
	require.ErrorIs(t, err, ErrInvalidPrivateKey)
	assert.Contains(t, err.Error(), "seed-only")
}

// RFC 9964 Appendix A.1 ML-DSA-44 example (AKP JWK "pub" member and JWS), verified through the signing method
func TestMLDSA_RFC9964AppendixA(t *testing.T) {
	const pubB64 = "unH59k4RuutY-pxvu24U5h8YZD2rSVtHU5qRZsoBmBMcRPgmu9VuNOVdteXi1zNIXjnqJg_GAAxepLqA00Vc3lO0bzRIKu39VFD8" +
		"Lhuk8l0V-cFEJC-zm7UihxiQMMUEmOFxe3x1ixkKZ0jqmqP3rKryx8tSbtcXyfea64QhT6XNje2SoMP6FViBDxLHBQo2dwjRls0k" +
		"5a-XSQSu2OTOiHLoaWsLe8pQ5FLNfTDqmkrawDEdZyxr3oSWJAsHQxRjcIiVzZuvwxYy1zl2STiP2vy_fTBaPemkleynQzqPg7oP" +
		"CyXEE8bjnJbrfWkbNNN8438e6tHPIX4l7zTuzz98YPhLjt_d6EBdT4MldsYe-Y4KLyjaGHcAlTkk9oa5RhRwW89T0z_t1DSO3dvf" +
		"KLUGXh8gd1BD6Fz5MfgpF5NjoafnQEqDjsAAhrCXY4b-Y3yYJEdX4_dp3dRGdHG_rWcPmgX4JG7lCnser4f8QGnDriqiAzJYEXeS" +
		"8LzUngg_0bx0lqv_KcyU5IaLISFO0xZSU5mmEPvdSoDnyAcV8pV44qhLtAvd29n0ehG259oRihtljTWeiu9V60a1N2tbZVl5mEqS" +
		"K-6_xZvNYA1TCdzNctvweH24unV7U3wer9XA9Q6kvJWDVJ4oKaQsKMrCSMlteBJMRxWbGK7ddUq6F7GdQw-3j2M-qdJvVKm9UPjY" +
		"9rc1lPgol25-oJxTu7nxGlbJUH-4m5pevAN6NyZ6lfhbjWTKlxkrEKZvQXs_Yf6cpXEwpI_ZJeriq1UC1XHIpRkDwdOY9MH3an4R" +
		"dDl2r9vGl_IwlKPNdh_5aF3jLgn7PCit1FNJAwC8fIncAXgAlgcXIpRXdfJk4bBiO89GGccSyDh2EgXYdpG3XvNgGWy7npuSoNTE" +
		"7WIyblAk13UQuO4sdCbMIuriCdyfE73mvwj15xgb07RZRQtFGlFTmnFcIdZ90zDrWXDbANntv7KCKwNvoTuv64bY3HiGbj-NQ-U9" +
		"eMylWVpvr4hrXcES8c9K3PqHWADZC0iIOvlzFv4VBoc_wVflcOrL_SIoaNFCNBAZZq-2v5lAgpJTqVOtqJ_HVraoSfcKy5g45p-q" +
		"ULunXj6Jwq21fobQiKubBKKOZwcJFyJD7F4ACKXOrz-HIvSHMCWW_9dVrRuCpJw0s0aVFbRqopDNhu446nqb4_EDYQM1tTHMozPd" +
		"_jKxRRD0sH75X8ZoToxFSpLBDbtdWcenxj-zBf6IGWfZnmaetjKEBYJWC7QDQx1A91pJVJCEgieCkoIfTqkeQuePpIyu48g2FG3P" +
		"1zjRF-kumhUTfSjo5qS0YiZQy0E1BMs6M11EvuxXRsHClLHoy5nLYI2Sj4zjVjYyxSHyPRPGGo9hwB34yWxzYNtPPGiqXS_dNCpi" +
		"_zRZwRY4lCGrQ-hYTEWIK1Dm5OlttvC4_eiQ1dv63NiGkLRJ5kJA3bICN0fzCDY-MBqnd1cWn8YVBijVkgtaoascjL9EywDgJdeH" +
		"nXK0eeOvUxHHhXJVkNqcibn8O4RQdpVU60TSA-uiu675ytIjcBHC6kTv8A8pmkj_4oypPd-F92YIJC741swkYQoeIHj8rE-ThcMU" +
		"kF7KqC5VORbZTRp8HsZSqgiJcIPaouuxd1-8Rxrid3fXkE6p8bkrysPYoxWEJgh7ZFsRCPDWX-yTeJwFN0PKFP1j0F6YtlLfK5wv" +
		"-c4F8ZQHA_-yc_gODicy7KmWDZgbTP07e7gEWzw4MFRrndjbDQ"
	const jws = "eyJhbGciOiJNTC1EU0EtNDQiLCJraWQiOiJUNHhsNzBTN01UNlplcTZyOVY5ZlBKR1ZuNzZ3Zm5YSjIxLWd5bzBHdTZvIn0.SXTi" +
		"gJlzIGEgZGFuZ2Vyb3VzIGJ1c2luZXNzLCBGcm9kbywgZ29pbmcgb3V0IHlvdXIgZG9vci4.knI1Q_9CIzLH5Xy94Kkc7WVKqZcA" +
		"gtJ3mNf0GUj1uLA6YXAWFJfXkh-zQxUtEl3UIC7zPCiUwKTDR6ZsuUmFj8Ctb_6aH64hElN7weS_1m5okCy8GqHNL2lsfclCH3Y2" +
		"f4QNP-DLVS1XsuboDA7Dw3ir2IdYKIfWJyIU7ROHgd24nuun1zJbxcLJC2EKt2M8R0wZudcIE9nm5oPzYXq0z-hPsKoXp9leVYkq" +
		"gMmO9Lo8SP_1YYIEth3B8v-GuP249KDTFRKPjISmK4aPCknjtjihHsQVv2XePXxKExatHl4qhsiiW-y-EJXa1Kfw4WYpLA7B4_5I" +
		"ds--cIJmIx7f6xxAWKh5qoBWq1QIOaaFuzsAraRW3NOEuzThew1En85gI3GcRTZGp-VDGyxHm0Al04cyWo2bxAVOF0fbDc265iP2" +
		"mCNw6Qg10jIJeAhGB4OAMYcBUWJAG0l1MN1U_koEmGh5dXKnQTRl461ea_Cq3DLkcA2Dj2woWUFyDTmQ8oO_yheASfJacyRm7_su" +
		"j88z5XFNo8F53P8OxTG9xUPlrwvH-TAq7AH3NU4SNXApyVKTU3zhx1tJ34nlTILcTujXVJVo_f0DZfUxr6JSCYqvy4z1Kl0wDQzd" +
		"55aopyFtQxvOPhcCHbAN34g2Ug750Jm835fl7NOxcqoMbuTcgH68kr37M-Pdh2K9WazXUJgCupgdIWW8WjfOjmTiF59CrVtfVtK2" +
		"qDzF40OENCfqtNPQlZe5cN5p0P8arj4USB8HCPh7NdqQBAeWrw0wsYhdiM39lrSkA8mLRYMhZnqKGCTPCrHXDdEjRKYRNaqIUT44" +
		"laYl5c27K0v-ozjKPu6tzEhkYSC4XZ3LehEFtmAzOE0mHbhKMgXqjoPJjOrGIPibX3jwK8_Q5RmMOXtXo8R3vXfBaUdQoLeeyywN" +
		"YE0nIcsl4z5a8_utwEFiVf0VK2pdviyiOPVSi3zOMAmqz6gFhVy8aMMQOWZAEAuTyDw7ZWG6diwptmrgSXZotW63I19S2ZH7keCX" +
		"RIq_pFLuYhOuG6dD4MkouILRdC9bXZMLrNDq7COpUOO86aQVlYd0pR935WpUw-V6obSRnHlRFZSmUSIB7h1Q0ImciRzojN93Xhw7" +
		"qpzGzdzDEO3OOTayXaSG_0YHQyy-eH4hBbmgt_LBx120g1eY4XHeHFRfTfetHkL5ZZusX1jQ_nk9ez4XBG_6hRtTNSuVBsYlH8-K" +
		"UuR5-qTP8dkvRf8Wk2hHoUr2sz5YO_xDFCMMTrt8ahiMyfjo5ih5Fwo3riFbFUGKibniTLXspFd4spcNK_WchlZLRgkPK4jh6Z_X" +
		"8JJkHxvQhpyouHQFyGxgBrl24x-_EB1zbWMhJthmm8DiKt-nzKaJz8Cju1-HwCpg76CRqRsEz2hyKEpbb4M5KQSj3AsENCroVmQ5" +
		"QIv3K2XNRkve4vjBmP6sV2b6GSY_UeRvPElA7SUgBGTKbn-c0aYhBuB8plPhRTBa55_cFqAmNmavF1-fdMktJuIaH2f-K0zZCzbH" +
		"w54998T7kIWgyMsyGCAvynEB_khOqwT7tCjg5HQ8SIjdnRYW0kjZfjt5LJbGA-PnRo8gPVQVGeYDP2vsSXhNJY94AitKCY1srcSs" +
		"uYDrhNBKrnoJ1uEsMPVHsgFw_ZHMyAEaVQughSNW4fm8q6_1Nv4zLutDITzmAL6a6i6-WS6QRIs_4VUtwr5cXXIFDDeHVWeGcNiv" +
		"Q6W9urEUP4crguiq7z_DTiYaGfUksub-T7mw0zU8ZoOSd5pUTpJLv-IYIUAl6CscHvunnRLEKqpW1Sa1dcFZs5VP4AfR3mg7wX4V" +
		"lq1AHnpFxE2L1LZiKoTc9jDEOvTDkxr86gMkwMm6RdyPF_q48AVJ1br8Qp88-4B84X52zZ5cw-IJYe-HiVJ29LpeYm340_rWivpy" +
		"-UB5i9TKlMrxf94y1okzZTPbP3_v1_XX0nE7RTLz98EA96euJ7l3EpbEqks7mh6i1FJNnvvlM_u29sYobJ6PUT-i1VlQnF_JBARK" +
		"Ez74pBXm1l5Y5Lo15rsIlaQHinUBCO8fHCHI59LAfKusN4JmodDqLYwkWijEL_sfrC6LtrbXqpM1pw09zSrs_tS1RQ-LnWHuPrU5" +
		"KLCzv53JKrh8lU_cdBowe_F-Ib_Ui4bQ2FME-0mnyG0XijHUsrGMZ9dfowvIkr83JpqwlFOZAwMmSGPNPEJRw9kDshjotndUB5S1" +
		"UCfv_U4IoVn7WgvxeCS-BBxqyWfh7YTdf73EnmGwVYxVjlXaHCeeTZmUacnT4MQUAcbFjTq6BBlboAQGWP2FZWpd6HNnruv744Ve" +
		"WmfgLk9z5567wFhwuXMkmE2xvDo4wP80xutjUfsePx5YkLxhY1XsWqTZr19tInxJWWq8RLZsWPmtq5wZ5ucBMasCLpOABenYZdSA" +
		"cQNhC73wLS0Z2s1HQhBoIl7lr1p372LZs_Seu1u_8Fo7DoJqRpKaNoc2_JUMmn7TUZS8zLyzxgeq8R8iNbRP20DwDBNXocsTDBKa" +
		"QrtB-QiEPySQtJa4G61XeNZyh5aGzfoWZ9OmjZG9pbbehcqwIrt-ESjPyeT6sfSrvOfTZr7fBXwpUs2rS4BrlNse5g_h8CQiik8a" +
		"aOTOEPkXiyg4s5DewRlgDZHS-3g-YXPUIBNO62_HxknkMpkJvKW-tkvDbgtxvy4nG80ul6W_KeRsoEKDTRYNKZWxXjZITNa0h6ag" +
		"nwNCJKEbFg3Qhre394c0i60mfP9YIgKTXrCX3Yt2eX-6mPzYmLbSbV5jH69v6WZqYV2WAj-9DU0diR4hOfYQaJnBZhTtKb-SQsYi" +
		"FuN1BDJ3v9eM9K8hq91NBdCHVa-Thk9Dov-JkcTZnZGRRyW5yXHUV4NOEltBXh8GkjjDvs5Yo3u-2rPCXjK1aGPSI1W8BaUJLQY5" +
		"sbfAVCAuUHBv-Vlh5Qamt-lgeKguhqTSuy-tjabOb5kiBOG7xGQt3z-XYXtnWFDCii-5h11XfZsQ-xQxy8gSfdMz4hDK9Nw_VQt6" +
		"fzWiQY0Th_dHzVki0MUfVfsDUjgblhD6j0wgbs3zdj-GM3rtt8oit0wXx11bIOaOKgf07tP0wimVXMRqRWe7LCUAKTE5PkRKU1x_" +
		"h4iusrzi5uwKDhc4SmRwm6KssNrmCAkiNDZCREVKd3yMnrjA4PAGDzdKWVplcHJ6jKmrsbrEztHd9QAAAAAAAAAAAAAAABIfMEQ"

	pubBytes, err := base64.RawURLEncoding.DecodeString(pubB64)
	require.NoError(t, err)
	pub, err := mldsa.NewPublicKey(mldsa.MLDSA44(), pubBytes)
	require.NoError(t, err)

	parts := strings.Split(jws, ".")
	require.Len(t, parts, 3)
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	require.NoError(t, err)

	assert.NoError(t, SigningMethodMLDSA44.Verify(parts[0]+"."+parts[1], sig, pub))
	assert.Error(t, SigningMethodMLDSA44.Verify(parts[0]+"."+parts[1]+"x", sig, pub))
}
