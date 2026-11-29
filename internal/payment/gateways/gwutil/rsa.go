package gwutil

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
)

// MinRSAKeyBits is the smallest RSA key size a gateway accepts.
const MinRSAKeyBits = 2048

func keyDER(raw string) (block *pem.Block, der []byte, err error) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\r", ""))
	if s == "" {
		return nil, nil, errors.New("empty key")
	}
	if strings.Contains(s, "-----BEGIN") {
		b, _ := pem.Decode([]byte(s))
		if b == nil {
			return nil, nil, errors.New("invalid PEM")
		}
		return b, b.Bytes, nil
	}
	der, err = base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
	if err != nil {
		return nil, nil, errors.New("invalid base64")
	}
	return nil, der, nil
}

// ParseRSAPrivateKey accepts PKCS#1 or PKCS#8 RSA private keys (at least MinRSAKeyBits) as PEM or bare base64.
// Errors start with "private key".
func ParseRSAPrivateKey(raw string) (*rsa.PrivateKey, error) {
	block, der, err := keyDER(raw)
	if err != nil {
		return nil, fmt.Errorf("private key: %w", err)
	}
	var key *rsa.PrivateKey
	switch {
	case block != nil && block.Type == "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(der)
	case block != nil && block.Type == "PRIVATE KEY":
		key, err = pkcs8RSA(der)
	case block != nil:
		err = fmt.Errorf("unsupported PEM type %q", block.Type)
	default:
		if key, err = pkcs8RSA(der); err != nil {
			key, err = x509.ParsePKCS1PrivateKey(der)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("private key: %w", err)
	}
	if key.N.BitLen() < MinRSAKeyBits {
		return nil, fmt.Errorf("private key must be at least %d bits", MinRSAKeyBits)
	}
	return key, nil
}

func pkcs8RSA(der []byte) (*rsa.PrivateKey, error) {
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an RSA key")
	}
	return rk, nil
}

// ParseRSAPublicKey accepts X.509 SPKI or PKCS#1 RSA public keys (at least MinRSAKeyBits) as PEM or bare base64.
// Errors start with "public key".
func ParseRSAPublicKey(raw string) (*rsa.PublicKey, error) {
	block, der, err := keyDER(raw)
	if err != nil {
		return nil, fmt.Errorf("public key: %w", err)
	}
	var key *rsa.PublicKey
	switch {
	case block != nil && block.Type == "RSA PUBLIC KEY":
		key, err = x509.ParsePKCS1PublicKey(der)
	case block != nil && block.Type == "PUBLIC KEY":
		key, err = pkixRSA(der)
	case block != nil:
		err = fmt.Errorf("unsupported PEM type %q", block.Type)
	default:
		if key, err = pkixRSA(der); err != nil {
			key, err = x509.ParsePKCS1PublicKey(der)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("public key: %w", err)
	}
	if key.N.BitLen() < MinRSAKeyBits {
		return nil, fmt.Errorf("public key must be at least %d bits", MinRSAKeyBits)
	}
	return key, nil
}

func pkixRSA(der []byte) (*rsa.PublicKey, error) {
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	rk, ok := k.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("not an RSA key")
	}
	return rk, nil
}

// SignSHA256RSA signs content with SHA256withRSA (PKCS#1 v1.5) and returns standard base64.
func SignSHA256RSA(key *rsa.PrivateKey, content string) (string, error) {
	sum := sha256.Sum256([]byte(content))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// Signature verification errors of VerifySHA256RSA.
var (
	ErrSignatureEncoding = errors.New("invalid signature encoding")
	ErrSignatureMismatch = errors.New("signature mismatch")
)

// VerifySHA256RSA verifies a standard-base64 SHA256withRSA (PKCS#1 v1.5) signature of content.
func VerifySHA256RSA(pub *rsa.PublicKey, content, sign string) error {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sign))
	if err != nil {
		return ErrSignatureEncoding
	}
	sum := sha256.Sum256([]byte(content))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig); err != nil {
		return ErrSignatureMismatch
	}
	return nil
}
