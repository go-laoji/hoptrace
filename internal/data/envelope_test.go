package data

import (
	"testing"
)

func TestEnvelopeCipher_SealOpenAndStrictMode(t *testing.T) {
	// 严格模式拒绝空密钥与默认开发密钥
	if _, err := NewEnvelopeCipher("", 1, true); err == nil {
		t.Fatal("expected error for empty secret in strict mode")
	}
	if _, err := NewEnvelopeCipher(defaultDevSecretKey, 1, true); err == nil {
		t.Fatal("expected error for default secret in strict mode")
	}

	c1, err := NewEnvelopeCipher("prod-strong-kek-01", 2, true)
	if err != nil {
		t.Fatalf("NewEnvelopeCipher failed: %v", err)
	}
	ct1, dek1, kv, err := c1.Seal("super-secret-password")
	if err != nil {
		t.Fatalf("Seal failed: %v", err)
	}
	if kv != 2 {
		t.Fatalf("expected key version 2, got %d", kv)
	}
	// 同明文二次加密应产出不同密文与不同 DEK
	ct2, dek2, _, err := c1.Seal("super-secret-password")
	if err != nil {
		t.Fatalf("Seal 2 failed: %v", err)
	}
	if ct1 == ct2 || dek1 == dek2 {
		t.Fatal("expected distinct ciphertext and wrapped DEK per seal")
	}

	got, err := c1.Open(ct1, dek1)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if got != "super-secret-password" {
		t.Fatalf("got %q, want super-secret-password", got)
	}

	// 错误 KEK 无法解密
	cWrong, _ := NewEnvelopeCipher("another-kek", 2, true)
	if _, err := cWrong.Open(ct1, dek1); err == nil {
		t.Fatal("expected error decrypting with wrong KEK")
	}

	// 篡改密文应报错
	if _, err := c1.Open(ct1+"A", dek1); err == nil {
		t.Fatal("expected error on tampered ciphertext")
	}
}
