package authcompat

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 10

func SignJWT(payload any, secret string) (string, error) {
	header := map[string]string{
		"alg": "HS256",
		"typ": "JWT",
	}

	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", err
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(payloadJSON)

	return signingInput + "." + signHS256(signingInput, secret), nil
}

func VerifyJWT(token string, secret string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("jwt must have three parts")
	}

	signingInput := parts[0] + "." + parts[1]
	expectedSignature := signHS256(signingInput, secret)
	if !hmac.Equal([]byte(expectedSignature), []byte(parts[2])) {
		return nil, errors.New("jwt signature mismatch")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("decode jwt header: %w", err)
	}

	var header struct {
		Algorithm string `json:"alg"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, fmt.Errorf("parse jwt header: %w", err)
	}
	if header.Algorithm != "HS256" {
		return nil, fmt.Errorf("unsupported jwt algorithm %q", header.Algorithm)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decode jwt payload: %w", err)
	}

	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, fmt.Errorf("parse jwt payload: %w", err)
	}

	return claims, nil
}

func FixedEncryption(plaintext string, secret string) (string, error) {
	key, iv := deriveLegacyKeyIV(secret)

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	padded := pkcs7Pad([]byte(plaintext), block.BlockSize())
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)

	return hex.EncodeToString(ciphertext), nil
}

func FixedDecryption(ciphertextHex string, secret string) (string, error) {
	key, iv := deriveLegacyKeyIV(secret)

	ciphertext, err := hex.DecodeString(ciphertextHex)
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return "", errors.New("ciphertext is not a non-empty AES block sequence")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	plaintext := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plaintext, ciphertext)

	unpadded, err := pkcs7Unpad(plaintext, block.BlockSize())
	if err != nil {
		return "", err
	}

	return string(unpadded), nil
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}

	return string(hash), nil
}

func ComparePassword(password string, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func signHS256(signingInput string, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func deriveLegacyKeyIV(secret string) ([]byte, []byte) {
	const keyLength = 32
	const ivLength = 16

	derived := make([]byte, 0, keyLength+ivLength)
	var previous []byte
	passphrase := []byte(secret)

	for len(derived) < keyLength+ivLength {
		h := md5.New()
		h.Write(previous)
		h.Write(passphrase)
		previous = h.Sum(nil)
		derived = append(derived, previous...)
	}

	return derived[:keyLength], derived[keyLength : keyLength+ivLength]
}

func pkcs7Pad(value []byte, blockSize int) []byte {
	paddingLength := blockSize - len(value)%blockSize
	padding := bytes.Repeat([]byte{byte(paddingLength)}, paddingLength)
	return append(append([]byte{}, value...), padding...)
}

func pkcs7Unpad(value []byte, blockSize int) ([]byte, error) {
	if len(value) == 0 || len(value)%blockSize != 0 {
		return nil, errors.New("invalid PKCS#7 payload size")
	}

	paddingLength := int(value[len(value)-1])
	if paddingLength == 0 || paddingLength > blockSize || paddingLength > len(value) {
		return nil, errors.New("invalid PKCS#7 padding length")
	}

	for _, b := range value[len(value)-paddingLength:] {
		if int(b) != paddingLength {
			return nil, errors.New("invalid PKCS#7 padding")
		}
	}

	return value[:len(value)-paddingLength], nil
}
