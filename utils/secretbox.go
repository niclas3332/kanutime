package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

// SecretKeySize is the length of the key SealSecret and OpenSecret take: AES-256.
const SecretKeySize = 32

// ErrSecretUnreadable means a sealed secret cannot be opened: the key changed, or the
// stored text is damaged. Either way the secret is lost and has to be entered again.
var ErrSecretUnreadable = errors.New("secret cannot be decrypted with the configured key")

// SealSecret encrypts plaintext with AES-256-GCM and returns base64(nonce || ciphertext).
// A fresh random nonce is used for every call.
func SealSecret(key []byte, plaintext string) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// OpenSecret reverses SealSecret. Any failure - wrong key, damaged or foreign text -
// is reported as ErrSecretUnreadable.
func OpenSecret(key []byte, sealed string) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < gcm.NonceSize()+gcm.Overhead() {
		return "", ErrSecretUnreadable
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", ErrSecretUnreadable
	}
	return string(plaintext), nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != SecretKeySize {
		return nil, fmt.Errorf("secret key must be %d bytes, got %d", SecretKeySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
