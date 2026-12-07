package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"runtime"
	"testing"
)

func TestPBKDF2SHA1RFC6070Vector(t *testing.T) {
	got := hex.EncodeToString(pbkdf2SHA1([]byte("password"), []byte("salt"), 1, 20))
	want := "0c60c80f961f0e71f3a9b524af6012062fe037a6"
	if got != want {
		t.Fatalf("pbkdf2SHA1 = %s, want %s", got, want)
	}
}

func TestPKCS7Unpad(t *testing.T) {
	if got := string(pkcs7Unpad([]byte("abc\x01"))); got != "abc" {
		t.Fatalf("unpad = %q", got)
	}
	// Invalid padding is returned unchanged rather than panicking.
	bad := []byte("abc\x05")
	if got := string(pkcs7Unpad(bad)); got != string(bad) {
		t.Fatalf("invalid padding should be unchanged, got %q", got)
	}
	if got := pkcs7Unpad(nil); len(got) != 0 {
		t.Fatalf("nil input should stay empty, got %v", got)
	}
}

func TestDecryptChromiumValueGCM(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("AES-GCM cookie format is used on Windows Chromium")
	}
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	for i := range nonce {
		nonce[i] = byte(0xA0 + i)
	}
	plain := []byte("SESSDATA-value")
	encrypted := append([]byte("v10"), nonce...)
	encrypted = gcm.Seal(encrypted, nonce, plain, nil)

	got, err := decryptChromiumValue(encrypted, key)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(plain) {
		t.Fatalf("decrypt = %q, want %q", got, string(plain))
	}
	if _, err := decryptChromiumValue(append([]byte("v20"), encrypted[3:]...), key); err == nil {
		t.Fatal("v20 app-bound cookies should produce a clear error")
	}
}

func TestBase64DecodeRaw(t *testing.T) {
	if _, err := base64Decode("YWJj"); err != nil {
		t.Fatal(err)
	}
}
