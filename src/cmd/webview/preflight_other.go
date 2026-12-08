//go:build !windows

package webview

// Preflight 在非 Windows 平台不需檢查 WebView2。
func Preflight() error {
	return nil
}
