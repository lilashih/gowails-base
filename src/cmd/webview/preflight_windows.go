//go:build windows

package webview

import (
	"fmt"
	"os/exec"
	"strings"

	"gbase/src/logger"

	"github.com/wailsapp/wails/webview2/webviewloader"
	"golang.org/x/sys/windows"
)

const downloadURL = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
const dialogYes = 6

// Preflight 確認系統已安裝 WebView2 Runtime，若未安裝則提示並開啟官方下載頁。
func Preflight() error {
	if version, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err == nil && strings.TrimSpace(version) != "" {
		return nil
	} else {
		logger.Error("啟動失敗：未偵測到可用的 Microsoft Edge WebView2 Runtime：%v", err)
	}

	if messageBox("無法啟動面板", "此電腦缺少 Microsoft Edge WebView2 Runtime。\n請安裝後再開啟面板。\n\n是否開啟微軟官方下載頁面？", windows.MB_YESNO|windows.MB_ICONERROR) == dialogYes {
		if openErr := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", downloadURL).Start(); openErr != nil {
			logger.Error("開啟 WebView2 下載頁失敗：%v", openErr)
		}
	}

	return fmt.Errorf("未偵測到可用的 WebView2 Runtime")
}

func messageBox(title, body string, flags uint32) int32 {
	text, _ := windows.UTF16PtrFromString(body)
	caption, _ := windows.UTF16PtrFromString(title)
	result, err := windows.MessageBox(0, text, caption, flags|windows.MB_SETFOREGROUND)
	if err != nil {
		logger.Error("顯示 Windows 提示失敗：%v", err)
	}
	return result
}
