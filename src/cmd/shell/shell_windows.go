//go:build windows

package shell

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	utf8CommandPrefix = "chcp 65001 >nul && "
	cpACP             = 0
)

var (
	modKernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procMultiByteToWideChar = modKernel32.NewProc("MultiByteToWideChar")
)

func configureBackgroundCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func configureTimeoutCommand(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NEW_PROCESS_GROUP
}

func terminateCommandTree(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}

	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if output, err := kill.CombinedOutput(); err != nil {
		_ = cmd.Process.Kill()
		return fmt.Errorf("taskkill failed: %w: %s", err, DecodeCommandOutput(output))
	}

	return nil
}

// WithUTF8Command 在非空白指令前加上 chcp 65001，確保 Windows 命令列以 UTF-8 編碼執行
func WithUTF8Command(commandLine string) string {
	if strings.TrimSpace(commandLine) == "" {
		return commandLine
	}

	return utf8CommandPrefix + commandLine
}

func buildShellCommand(commandLine string, dir string) *exec.Cmd {
	cmd := exec.Command("cmd", "/C", WithUTF8Command(commandLine))
	cmd.Dir = dir

	return cmd
}

func buildConsoleCommand(commandLine string, dir string) *exec.Cmd {
	/*
	   start "" /WAIT cmd /C <commandLine>
	   - start ""      → 真正開新黑窗
	   - /WAIT         → 等 <commandLine> 結束才結束 start
	   - cmd /C        → 指令跑完自動關視窗
	*/
	cmd := exec.Command("cmd", "/C", "start", "", "/WAIT", "cmd", "/C", WithUTF8Command(commandLine))
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_CONSOLE,
	}

	return cmd
}

// DecodeCommandOutput 將子程序輸出轉為 UTF-8 字串；若非合法 UTF-8，在 Windows 下以系統預設字碼頁 (CP_ACP) 解碼
func DecodeCommandOutput(b []byte) string {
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
