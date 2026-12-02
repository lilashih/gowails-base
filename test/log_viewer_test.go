package test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gbase/src/service/log_viewer"
)

func TestLogViewerExternalTextFileLifecycle(t *testing.T) {
	// 在日誌目錄以外建立外部純文字檔（包含無副檔名檔案）
	externalDir := filepath.Join(t.TempDir(), "external")
	if err := os.MkdirAll(externalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	externalTxt := filepath.Join(externalDir, "app_output.txt")
	if err := os.WriteFile(externalTxt, []byte("line 1\r\nline 2\r\nline 3"), 0o600); err != nil {
		t.Fatal(err)
	}
	extensionlessFile := filepath.Join(externalDir, "syslog")
	if err := os.WriteFile(extensionlessFile, []byte("alpha\nbeta\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := log_viewer.NewService()

	// 選擇外部 .txt 檔案後應可正常分批讀取與統計行數
	resolved, err := svc.SetCurrentFile(externalTxt)
	if err != nil {
		t.Fatalf("SetCurrentFile 失敗：%v", err)
	}
	if resolved != filepath.Clean(externalTxt) {
		t.Fatalf("預期路徑 %q，實際為 %q", filepath.Clean(externalTxt), resolved)
	}

	first, err := svc.ReadFirstLines(resolved, 2)
	if err != nil {
		t.Fatalf("ReadFirstLines 失敗：%v", err)
	}
	if len(first.Lines) != 2 || first.Lines[0] != "line 1" || first.Lines[1] != "line 2" || first.EOF {
		t.Fatalf("前兩行讀取結果非預期：%+v", first)
	}

	next, err := svc.LoadNext(resolved, first.NextStart, 2)
	if err != nil {
		t.Fatalf("LoadNext 失敗：%v", err)
	}
	if len(next.Lines) != 1 || next.Lines[0] != "line 3" || !next.EOF {
		t.Fatalf("後續讀取結果非預期：%+v", next)
	}

	total, err := svc.CountLines(resolved)
	if err != nil {
		t.Fatalf("CountLines 失敗：%v", err)
	}
	if total != 3 {
		t.Fatalf("預期總行數 3，實際為 %d", total)
	}

	// 無副檔名純文字檔也應支援載入
	if _, err := svc.SetCurrentFile(extensionlessFile); err != nil {
		t.Fatalf("無副檔名純文字檔載入失敗：%v", err)
	}
}

func TestLogViewerRejectsDirectoryAndBinaryFiles(t *testing.T) {
	tempDir := t.TempDir()

	validFile := filepath.Join(tempDir, "empty.txt")
	if err := os.WriteFile(validFile, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}

	gzFile := filepath.Join(tempDir, "archive.log.gz")
	if err := os.WriteFile(gzFile, []byte("not-plain-text"), 0o600); err != nil {
		t.Fatal(err)
	}

	binFile := filepath.Join(tempDir, "binary.dat")
	if err := os.WriteFile(binFile, []byte{'h', 'e', 'l', 0x00, 'o'}, 0o600); err != nil {
		t.Fatal(err)
	}

	svc := log_viewer.NewService()

	// 0 bytes 空純文字檔應允許開啟
	if _, err := svc.SetCurrentFile(validFile); err != nil {
		t.Fatalf("空純文字檔應允許開啟，卻回傳錯誤：%v", err)
	}

	// 傳入目錄路徑應拒絕且不覆蓋既有 curFile
	if _, err := svc.SetCurrentFile(tempDir); err == nil || !strings.Contains(err.Error(), "資料夾") {
		t.Fatalf("預期回傳資料夾錯誤，實際為：%v", err)
	}

	// 傳入 .gz 檔案應拒絕
	if _, err := svc.SetCurrentFile(gzFile); err == nil || !strings.Contains(err.Error(), "純文字") {
		t.Fatalf("預期拒絕壓縮檔，實際為：%v", err)
	}

	// 傳入含 NUL 位元組之二進位檔應拒絕
	if _, err := svc.SetCurrentFile(binFile); err == nil || !strings.Contains(err.Error(), "二進位") {
		t.Fatalf("預期拒絕二進位檔，實際為：%v", err)
	}
	if _, err := svc.ReadFirstLines(binFile, 10); err == nil || !strings.Contains(err.Error(), "二進位") {
		t.Fatalf("預期 ReadFirstLines 拒絕二進位檔，實際為：%v", err)
	}

	// 前述失敗不應影響既有的 curFile（傳入空字串沿用 curFile 應仍為 validFile）
	res, err := svc.ReadFirstLines("", 10)
	if err != nil {
		t.Fatalf("失敗後沿用既有 curFile 讀取失敗：%v", err)
	}
	if len(res.Lines) != 0 || !res.EOF {
		t.Fatalf("預期維持空檔案結果，實際為：%+v", res)
	}
}

func TestLogViewerTruncatesOverlongLineWithoutBreakingNextOffset(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "long.txt")
	longLine := strings.Repeat("a", 65*1024)
	content := longLine + "\r\nafter long line\n"
	if err := os.WriteFile(filePath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := log_viewer.NewService()
	first, err := svc.ReadFirstLines(filePath, 1)
	if err != nil {
		t.Fatalf("ReadFirstLines 失敗：%v", err)
	}
	if len(first.Lines) != 1 || !strings.Contains(first.Lines[0], "已截斷") {
		t.Fatalf("預期超長行會被安全截斷，實際為：%+v", first.Lines)
	}
	if first.EOF {
		t.Fatalf("預期尚未到 EOF")
	}

	next, err := svc.LoadNext(filePath, first.NextStart, 10)
	if err != nil {
		t.Fatalf("LoadNext 失敗：%v", err)
	}
	if len(next.Lines) != 1 || next.Lines[0] != "after long line" || !next.EOF {
		t.Fatalf("截斷後的下一行位移不正確，實際為：%+v", next)
	}
}

func TestLogViewerPickLogFileWithoutGUI(t *testing.T) {
	svc := log_viewer.NewService()
	if _, err := svc.PickLogFile(); err == nil {
		t.Fatal("無 GUI 環境呼叫 PickLogFile 應回傳錯誤")
	}
}
