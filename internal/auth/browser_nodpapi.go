//go:build !windows

package auth

import "errors"

// dpapiDecrypt is only available on Windows; cookies from other platforms use
// AES-CBC/GCM with a key obtained from the OS keyring.
func dpapiDecrypt([]byte) ([]byte, error) {
	return nil, errors.New("DPAPI 仅在 Windows 上可用")
}
