//go:build darwin

package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func chromiumSpecs() []chromiumSpec {
	home, _ := os.UserHomeDir()
	base := filepath.Join(home, "Library", "Application Support")
	return []chromiumSpec{
		{Name: "Chrome", DataDir: filepath.Join(base, "Google", "Chrome"), KeyService: "Chrome Safe Storage"},
		{Name: "Edge", DataDir: filepath.Join(base, "Microsoft Edge"), KeyService: "Microsoft Edge Safe Storage"},
		{Name: "Brave", DataDir: filepath.Join(base, "BraveSoftware", "Brave-Browser"), KeyService: "Brave Safe Storage"},
		{Name: "Chromium", DataDir: filepath.Join(base, "Chromium"), KeyService: "Chromium Safe Storage"},
	}
}

func firefoxRoots() []string {
	home, _ := os.UserHomeDir()
	return []string{filepath.Join(home, "Library", "Application Support", "Firefox")}
}

// chromiumMasterKey asks the macOS Keychain for the browser's safe-storage
// password, then derives the 16-byte AES key used by Chromium's AES-CBC scheme.
func chromiumMasterKey(spec chromiumSpec) ([]byte, error) {
	service := spec.KeyService
	if service == "" {
		return nil, errors.New("缺少 Keychain 服务名")
	}
	out, err := exec.Command("security", "find-generic-password", "-w", "-s", service).Output()
	if err != nil {
		return nil, fmt.Errorf("读取钥匙串失败 (%s): %w", service, err)
	}
	password := strings.TrimSpace(string(out))
	if password == "" {
		return nil, fmt.Errorf("钥匙串中未找到 %s", service)
	}
	return pbkdf2SHA1([]byte(password), []byte("saltysalt"), 1003, 16), nil
}

func unwrapOSCryptKey(key []byte) ([]byte, error) {
	// Chromium on macOS keeps the AES key in the Local State only on Windows;
	// this path is unused there but kept for completeness.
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
