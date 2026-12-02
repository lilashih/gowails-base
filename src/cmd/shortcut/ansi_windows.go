//go:build windows

package shortcut

import (
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

const cpACP = 0

var (
	modKernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procMultiByteToWideChar = modKernel32.NewProc("MultiByteToWideChar")
)

// decodeSystemANSI 將位元組轉換為 UTF-8 字串；若非合法 UTF-8，在 Windows 下以系統預設字碼頁 (CP_ACP) 解碼
func decodeSystemANSI(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if utf8.Valid(b) {
		return string(b)
	}

	ret, _, _ := procMultiByteToWideChar.Call(
		uintptr(cpACP),
		0,
		uintptr(unsafe.Pointer(&b[0])),
		uintptr(len(b)),
		0,
		0,
	)
	if ret == 0 {
		return string(b)
	}

	buf := make([]uint16, ret)
	ret, _, _ = procMultiByteToWideChar.Call(
		uintptr(cpACP),
		0,
		uintptr(unsafe.Pointer(&b[0])),
		uintptr(len(b)),
		uintptr(unsafe.Pointer(&buf[0])),
		ret,
	)
	if ret == 0 {
		return string(b)
	}

	return windows.UTF16ToString(buf[:ret])
}
