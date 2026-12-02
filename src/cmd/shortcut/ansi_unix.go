//go:build !windows

package shortcut

// decodeSystemANSI 在非 Windows 平台下直接將位元組轉為字串
func decodeSystemANSI(b []byte) string {
	return string(b)
}
