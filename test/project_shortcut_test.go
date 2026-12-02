package test

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unicode/utf16"

	"gbase/src/cmd/shortcut"
	"gbase/src/config"
	"gbase/src/logger"
	"gbase/src/service/panel/project"

	"github.com/lilashih/godailylog"
)

// buildTestLnkBytes 建立符合 MS-SHLLINK 規格的最小測試 .lnk 二進位資料
func buildTestLnkBytes(localBasePath string, relativePath string) []byte {
	var buf bytes.Buffer

	var flags uint32 = 0x80 // IsUnicode
	if localBasePath != "" {
		flags |= 0x02 // HasLinkInfo
	}
	if relativePath != "" {
		flags |= 0x08 // HasRelativePath
	}

	// ShellLinkHeader (76 bytes)
	header := make([]byte, 0x4C)
	binary.LittleEndian.PutUint32(header[0:4], 0x4C)
	copy(header[4:20], []byte{
		0x01, 0x14, 0x02, 0x00,
		0x00, 0x00, 0x00, 0x00,
		0xC0, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x46,
	})
	binary.LittleEndian.PutUint32(header[20:24], flags)
	buf.Write(header)

	// LinkInfo
	if localBasePath != "" {
		baseBytes := append([]byte(localBasePath), 0)
		suffixBytes := []byte{0}
		// HeaderSize = 0x1C (28 bytes)
		infoSize := 0x1C + len(baseBytes) + len(suffixBytes)
		info := make([]byte, infoSize)
		binary.LittleEndian.PutUint32(info[0:4], uint32(infoSize))
		binary.LittleEndian.PutUint32(info[4:8], 0x1C)
		binary.LittleEndian.PutUint32(info[8:12], 0x01) // VolumeIDAndLocalBasePath
		binary.LittleEndian.PutUint32(info[12:16], 0x1C)
		binary.LittleEndian.PutUint32(info[16:20], 0x1C)
		binary.LittleEndian.PutUint32(info[20:24], 0)
		binary.LittleEndian.PutUint32(info[24:28], uint32(0x1C+len(baseBytes)))
		copy(info[0x1C:], baseBytes)
		copy(info[0x1C+len(baseBytes):], suffixBytes)
		buf.Write(info)
	}

	// StringData: RELATIVE_PATH (UTF-16LE)
	if relativePath != "" {
		u16 := utf16.Encode([]rune(relativePath))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(len(u16)))
		for _, ch := range u16 {
			_ = binary.Write(&buf, binary.LittleEndian, ch)
		}
	}

	// ExtraData TerminalBlock
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))

	return buf.Bytes()
}

func TestResolveWindowsShortcut(t *testing.T) {
	tempDir := t.TempDir()
	targetDir := filepath.Join(tempDir, "9920-local-server", "release")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}

	lnkPath := filepath.Join(tempDir, "release-9920.lnk")
	lnkBytes := buildTestLnkBytes(targetDir, `.\9920-local-server\release`)
	if err := os.WriteFile(lnkPath, lnkBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	resolved, err := shortcut.ResolveWindowsShortcut(lnkPath)
	if err != nil {
		t.Fatalf("ResolveWindowsShortcut 失敗：%v", err)
	}
	if resolved != filepath.Clean(targetDir) {
		t.Fatalf("預期解析路徑為 %q，實際為 %q", filepath.Clean(targetDir), resolved)
	}
}

func TestNewProjectsLoadsFromWindowsShortcut(t *testing.T) {
	tempDir := t.TempDir()
	projectsDir := filepath.Join(tempDir, "projects")
	externalReleaseDir := filepath.Join(tempDir, "external", "release-9920")

	if err := os.MkdirAll(projectsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(externalReleaseDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 建立目標專案的 project.json
	projectJSON := `[{
		"os": "` + runtime.GOOS + `",
		"title": "WebhisAPI",
		"key": "webhis_release_9920",
		"type": "exe",
		"start": "echo start",
		"stop": "echo stop",
		"install": ""
	}]`
	if err := os.WriteFile(filepath.Join(externalReleaseDir, "project.json"), []byte(projectJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	// 在 projectsDir 中建立指向 externalReleaseDir 的 .lnk 捷徑
	lnkPath := filepath.Join(projectsDir, "release-9920.lnk")
	if err := os.WriteFile(lnkPath, buildTestLnkBytes(externalReleaseDir, ""), 0o600); err != nil {
		t.Fatal(err)
	}

	// 在 projectsDir 中建立一個指向普通檔案的 .lnk（應被忽略）
	dummyFile := filepath.Join(tempDir, "readme.txt")
	if err := os.WriteFile(dummyFile, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	fileLnkPath := filepath.Join(projectsDir, "file-shortcut.lnk")
	if err := os.WriteFile(fileLnkPath, buildTestLnkBytes(dummyFile, ""), 0o600); err != nil {
		t.Fatal(err)
	}

	// 在 projectsDir 中建立一個沒有 project.json 的資料夾（應只寫入檔案日誌、不推送前端即時 log）
	emptyDir := filepath.Join(projectsDir, "no-project-json-dir")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}

	_ = useTestLogger(t, godailylog.LevelDebug)
	collector := &logEventCollector{}
	logger.SetEmitter(collector)

	origBasePath := config.Project.BasePath
	origJson := config.Project.Json
	config.Project.BasePath = projectsDir
	config.Project.Json = "project.json"
	t.Cleanup(func() {
		config.Project.BasePath = origBasePath
		config.Project.Json = origJson
	})

	projects, err := project.NewProjects()
	if err != nil {
		t.Fatalf("NewProjects 執行失敗：%v", err)
	}
	if len(collector.events) != 0 {
		t.Fatalf("讀取缺少 project.json 的目錄不應推送前端即時 log，實際收到：%+v", collector.events)
	}
	if len(projects) != 1 {
		t.Fatalf("預期載入 1 個專案，實際載入 %d 個", len(projects))
	}
	if projects[0].Config.Key != "webhis_release_9920" {
		t.Fatalf("預期專案 Key 為 webhis_release_9920，實際為 %q", projects[0].Config.Key)
	}
	if projects[0].Path != filepath.Clean(externalReleaseDir) {
		t.Fatalf("預期專案路徑為 %q，實際為 %q", filepath.Clean(externalReleaseDir), projects[0].Path)
	}
}
