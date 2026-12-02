package shortcut

import (
	"os"
	"path/filepath"
	"strings"
)

// IsWindowsShortcut 判斷檔案名稱或路徑是否為 Windows 捷徑檔 (.lnk)
func IsWindowsShortcut(path string) bool {
	return strings.EqualFold(filepath.Ext(strings.TrimSpace(path)), ".lnk")
}

// Resolve 嘗試將路徑作為捷徑（支援 symlink/junction 與 Windows .lnk）解析出目標路徑。
// 回傳值：
//   - target: 解析後的完整目標路徑
//   - isShortcut: 該項目是否為 symlink 或 .lnk 捷徑
//   - err: 當項目為 .lnk 捷徑但讀取或解析失敗時回傳錯誤
func Resolve(entryPath string) (target string, isShortcut bool, err error) {
	baseDir := filepath.Dir(entryPath)

	if symlink, linkErr := os.Readlink(entryPath); linkErr == nil {
		return resolveTargetPath(baseDir, symlink), true, nil
	}

	if IsWindowsShortcut(entryPath) {
		info, statErr := os.Stat(entryPath)
		if statErr == nil && info.IsDir() {
			return "", false, nil
		}

		resolved, lnkErr := ResolveWindowsShortcut(entryPath)
		if lnkErr != nil {
			return "", true, lnkErr
		}
		return resolveTargetPath(baseDir, resolved), true, nil
	}

	return "", false, nil
}

// ResolveWindowsShortcut 解析 Windows .lnk 捷徑檔並回傳目標路徑
func ResolveWindowsShortcut(lnkPath string) (string, error) {
	data, err := os.ReadFile(lnkPath)
	if err != nil {
		return "", err
	}

	target, err := ParseWindowsShortcutBytes(data)
	if err != nil {
		return "", err
	}

	if !filepath.IsAbs(target) && !isWindowsDrivePath(target) && lnkPath != "" {
		target = filepath.Join(filepath.Dir(lnkPath), target)
	}

	return filepath.Clean(target), nil
}

func resolveTargetPath(baseDir, target string) string {
	if filepath.IsAbs(target) || isWindowsDrivePath(target) {
		return filepath.Clean(target)
	}
	return filepath.Clean(filepath.Join(baseDir, target))
}
