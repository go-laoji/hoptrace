package data

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	defaultDevSecretKey = "hoptrace-dev-secret-change-me"
	envDataPrefix       = "env1:"
	envKEKPrefix        = "kek1:"
)

// EnvelopeCipher 信封加密器：KEK 保护每条记录独立的 256-bit 随机 DEK，DEK 用 AES-256-GCM 加密明文。
type EnvelopeCipher struct {
	kekAEAD    cipher.AEAD
	keyVersion int
}

// NewEnvelopeCipher 构建信封加密器。
// 当 requireExplicit 为 true 时，空密钥或内置默认开发密钥均会被拒绝，防止生产环境误用弱密钥。
func NewEnvelopeCipher(kek string, keyVersion int, requireExplicit bool) (*EnvelopeCipher, error) {
	kek = strings.TrimSpace(kek)
	if requireExplicit && (kek == "" || kek == defaultDevSecretKey) {
		return nil, errors.New("security.secret_key must be explicitly configured with a non-default secret")
	}
	if kek == "" {
		kek = defaultDevSecretKey
	}
	if keyVersion <= 0 {
		keyVersion = 1
	}
	sum := sha256.Sum256([]byte("hoptrace-envelope-kek:" + kek))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &EnvelopeCipher{kekAEAD: aead, keyVersion: keyVersion}, nil
}

func (e *EnvelopeCipher) KeyVersion() int {
	return e.keyVersion
}

// Seal 生成独立 32 字节 DEK 加密明文，并用 KEK 封装 DEK。
func (e *EnvelopeCipher) Seal(plain string) (ciphertext string, dekWrapped string, keyVersion int, err error) {
	if plain == "" {
		return "", "", e.keyVersion, nil
	}
	dek := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return "", "", 0, err
	}
	dataBlock, err := aes.NewCipher(dek)
	if err != nil {
		return "", "", 0, err
	}
	dataAEAD, err := cipher.NewGCM(dataBlock)
	if err != nil {
		return "", "", 0, err
	}
	dataNonce := make([]byte, dataAEAD.NonceSize())
	if _, err := io.ReadFull(rand.Reader, dataNonce); err != nil {
		return "", "", 0, err
	}
	sealedData := dataAEAD.Seal(dataNonce, dataNonce, []byte(plain), nil)

	kekNonce := make([]byte, e.kekAEAD.NonceSize())
	if _, err := io.ReadFull(rand.Reader, kekNonce); err != nil {
		return "", "", 0, err
	}
	wrappedDEK := e.kekAEAD.Seal(kekNonce, kekNonce, dek, nil)

	return envDataPrefix + base64.StdEncoding.EncodeToString(sealedData),
		envKEKPrefix + base64.StdEncoding.EncodeToString(wrappedDEK),
		e.keyVersion,
		nil
}

// Open 用 KEK 解封 DEK，再用 DEK 解密明文。
func (e *EnvelopeCipher) Open(ciphertext, dekWrapped string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	if !strings.HasPrefix(ciphertext, envDataPrefix) || !strings.HasPrefix(dekWrapped, envKEKPrefix) {
		return "", errors.New("invalid envelope ciphertext format")
	}
	rawWrapped, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dekWrapped, envKEKPrefix))
	if err != nil {
		return "", fmt.Errorf("decode wrapped dek: %w", err)
	}
	kns := e.kekAEAD.NonceSize()
	if len(rawWrapped) < kns {
		return "", errors.New("wrapped dek too short")
	}
	dek, err := e.kekAEAD.Open(nil, rawWrapped[:kns], rawWrapped[kns:], nil)
	if err != nil {
		return "", fmt.Errorf("unwrap dek: %w", err)
	}
	dataBlock, err := aes.NewCipher(dek)
	if err != nil {
		return "", err
	}
	dataAEAD, err := cipher.NewGCM(dataBlock)
	if err != nil {
		return "", err
	}
	rawData, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, envDataPrefix))
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	dns := dataAEAD.NonceSize()
	if len(rawData) < dns {
		return "", errors.New("envelope ciphertext too short")
	}
	plain, err := dataAEAD.Open(nil, rawData[:dns], rawData[dns:], nil)
	if err != nil {
		return "", fmt.Errorf("decrypt data: %w", err)
	}
	return string(plain), nil
}
