//go:build windows

package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

func chromiumSpecs() []chromiumSpec {
	local := os.Getenv("LOCALAPPDATA")
	return []chromiumSpec{
		{Name: "Chrome", DataDir: filepath.Join(local, "Google", "Chrome", "User Data")},
		{Name: "Edge", DataDir: filepath.Join(local, "Microsoft", "Edge", "User Data")},
		{Name: "Brave", DataDir: filepath.Join(local, "BraveSoftware", "Brave-Browser", "User Data")},
		{Name: "Chromium", DataDir: filepath.Join(local, "Chromium", "User Data")},
	}
}

func firefoxRoots() []string {
	if appData := os.Getenv("APPDATA"); appData != "" {
		return []string{filepath.Join(appData, "Mozilla", "Firefox")}
	}
	return nil
}

// chromiumMasterKey reads os_crypt.encrypted_key from Local State and unwraps
// it with DPAPI (Windows Chrome 80+).
func chromiumMasterKey(spec chromiumSpec) ([]byte, error) {
	return readLocalStateKey(spec.DataDir)
}

func unwrapOSCryptKey(key []byte) ([]byte, error) {
	const dpapiPrefix = "DPAPI"
	if len(key) >= len(dpapiPrefix) && string(key[:len(dpapiPrefix)]) == dpapiPrefix {
		key = key[len(dpapiPrefix):]
	}
	return dpapiDecrypt(key)
}

func decryptPlatformCookie(payload, key []byte) (string, error) {
	if len(key) == 0 {
		return "", errors.New("缺少 Chrome 加密密钥")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(payload) < gcm.NonceSize()+gcm.Overhead() {
		return "", errors.New("Cookie 密文长度异常")
	}
	plain, err := gcm.Open(nil, payload[:gcm.NonceSize()], payload[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

type dataBlob struct {
	cbData uint32
	pbData *byte
}

var (
	crypt32                = syscall.NewLazyDLL("crypt32.dll")
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	procLocalFree          = kernel32.NewProc("LocalFree")
	errDPAPINotAvailable   = errors.New("DPAPI 不可用")
)

func dpapiDecrypt(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("空 DPAPI 数据")
	}
	var in, out dataBlob
	in.cbData = uint32(len(data))
	in.pbData = &data[0]
	ok, _, callErr := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	if ok == 0 {
		if callErr != nil && callErr.Error() != "The operation completed successfully." {
			return nil, fmt.Errorf("%w: %v", errDPAPINotAvailable, callErr)
		}
		return nil, errDPAPINotAvailable
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	plain := make([]byte, out.cbData)
	copy(plain, unsafe.Slice(out.pbData, out.cbData))
	return plain, nil
}
