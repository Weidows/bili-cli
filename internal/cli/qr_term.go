package cli

import (
	"fmt"

	qrcode "github.com/skip2/go-qrcode"
)

// printQRCode renders a compact half-block QR code. When stdout is not a TTY
// or structured output is active, only the login URL is emitted.
func (a *App) printQRCode(loginURL string) {
	if a.Format != "" {
		fmt.Fprintf(a.Err, "登录链接: %s\n", loginURL)
		return
	}
	if !isTTY(a.Out) {
		fmt.Fprintln(a.Out, loginURL)
		return
	}
	qr, err := qrcode.New(loginURL, qrcode.Low)
	if err != nil {
		fmt.Fprintln(a.Out, loginURL)
		return
	}
	qr.DisableBorder = true
	matrix := qr.Bitmap()
	// One-module quiet zone keeps scanners happy without wasting space.
	size := len(matrix)
	padded := make([][]bool, size+2)
	padded[0] = make([]bool, size+2)
	padded[size+1] = make([]bool, size+2)
	for i, row := range matrix {
		line := make([]bool, size+2)
		copy(line[1:], row)
		padded[i+1] = line
	}

	fmt.Fprint(a.Out, "\n📱 请使用 Bilibili App 扫描二维码登录：\n")
	rows := len(padded)
	for y := 0; y < rows; y += 2 {
		top := padded[y]
		bottom := make([]bool, len(top))
		if y+1 < rows {
			bottom = padded[y+1]
		}
		line := make([]rune, len(top))
		for x := range top {
			switch {
			case top[x] && bottom[x]:
				line[x] = '█'
			case top[x] && !bottom[x]:
				line[x] = '▀'
			case !top[x] && bottom[x]:
				line[x] = '▄'
			default:
				line[x] = ' '
			}
		}
		fmt.Fprintln(a.Out, string(line))
	}
	fmt.Fprintf(a.Out, "\n%s\n\n", loginURL)
	fmt.Fprintln(a.Out, "⭐ 扫码后请在手机上确认登录...")
}
