//go:build linux

package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func chromiumSpecs() []chromiumSpec {
	home, _ := os.UserHomeDir()
	config := filepath.Join(home, ".config")
	return []chromiumSpec{
		{Name: "Chrome", DataDir: filepath.Join(config, "google-chrome"), KeyService: "chrome"},
		{Name: "Edge", DataDir: filepath.Join(config, "microsoft-edge"), KeyService: "microsoft-edge"},
		{Name: "Brave", DataDir: filepath.Join(config, "BraveSoftware", "Brave-Browser"), KeyService: "brave"},
		{Name: "Chromium", DataDir: filepath.Join(config, "chromium"), KeyService: "chromium"},
	}
}

func firefoxRoots() []string {
	home, _ := os.UserHomeDir()
	return []string{filepath.Join(home, ".mozilla", "firefox")}
}

// chromiumMasterKey reads the safe-storage password from Secret Service when
// available and falls back to Chrome's well-known "peanuts" default.
func chromiumMasterKey(spec chromiumSpec) ([]byte, error) {
	app := spec.KeyService
	if app == "" {
		app = "chrome"
	}
	lookups := [][]string{
		{"lookup", "xdg:schema", "chrome_libsecret_os_crypt_password_v2", "application", app},
		{"lookup", "application", app},
		{"lookup", "xdg:schema", "chrome_libsecret_os_crypt_password_v1", "application", app},
	}
	for _, args := range lookups {
		out, err := exec.Command("secret-tool", args...).Output()
		if err == nil && strings.TrimSpace(string(out)) != "" {
			return pbkdf2SHA1([]byte(strings.TrimSpace(string(out))), []byte("saltysalt"), 1, 16), nil
		}
	}
	// Basic password store (common for headless/basic setups).
	return pbkdf2SHA1([]byte("peanuts"), []byte("saltysalt"), 1, 16), nil
}

func unwrapOSCryptKey(key []byte) ([]byte, error) {
	// Linux Chromium does not use os_crypt.encrypted_key.
	return key, nil
}

func decryptPlatformCookie(payload, key []byte) (string, error) {
	if len(key) == 0 {
		return "", errors.New("缺少 Chrome 加密密钥")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	if len(payload) == 0 || len(payload)%aes.BlockSize != 0 {
		return "", errors.New("Cookie 密文长度异常")
	}
	iv := make([]byte, aes.BlockSize)
	for i := range iv {
		iv[i] = ' '
	}
	plain := make([]byte, len(payload))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, payload)
	return string(pkcs7Unpad(plain)), nil
}
