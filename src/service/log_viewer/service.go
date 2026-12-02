package log_viewer

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"gbase/src/cmd/explore"
	"gbase/src/logger"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	maxReadLineBytes    = 64 * 1024
	binaryCheckBytes    = 8 * 1024
	truncatedLineSuffix = " ...[行內容過長已截斷]"
)

type Service struct {
	ctx context.Context

	mu       sync.Mutex
	curFile  string
	tailStop context.CancelFunc
	dir      string
}

type TailEmitter interface {
	EmitLogTail(LogTailEvent)
}

var (
	emitterMu sync.RWMutex
	emitter   TailEmitter
)

func SetEmitter(next TailEmitter) {
	emitterMu.Lock()
	defer emitterMu.Unlock()
	emitter = next
}

type LogTailEvent struct {
	Path      string   `json:"path"`
	Lines     []string `json:"lines"`
	Timestamp string   `json:"timestamp"`
}

type LogFileItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type ChunkResult struct {
	Lines     []string `json:"lines"`
	NextStart int64    `json:"nextStart"`
	EOF       bool     `json:"eof"`
}

func NewService() *Service {
	return &Service{
		dir: logger.GetLogDir(),
	}
}

func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.ctx = ctx
	return nil
}

func (s *Service) ServiceShutdown() error {
	s.StopTail()
	return nil
}

func (s *Service) ListLogFiles() ([]LogFileItem, error) {
	files := []LogFileItem{}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		low := strings.ToLower(name)
		if strings.HasSuffix(low, ".log") || strings.HasSuffix(low, ".txt") {
			files = append(files, LogFileItem{
				Name: name,
				Path: filepath.Clean(filepath.Join(s.dir, name)),
			})
		}
	}

	sort.Slice(files, func(i, j int) bool {
		ni := strings.ToLower(files[i].Name)
		nj := strings.ToLower(files[j].Name)
		if ni == nj {
			return files[i].Path < files[j].Path
		}
		return ni < nj
	})

	return files, nil
}

// PickLogFile 開啟系統原生檔案選擇視窗，讓使用者選取任意位置的純文字或日誌檔案
func (s *Service) PickLogFile() (string, error) {
	initialDir := s.initialPickerDir()

	picked, err := defaultFilePicker(initialDir)
	if err != nil {
		if isDialogCancelledError(err) {
			return "", nil
		}
		return "", err
	}

	picked = strings.TrimSpace(picked)
	if picked == "" {
		return "", nil
	}

	return filepath.Clean(picked), nil
}

func (s *Service) SetCurrentFile(path string) (string, error) {
	path, err := s.resolveTextFile(path)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	s.curFile = path
	s.mu.Unlock()

	return path, nil
}

func (s *Service) ReadFirstLines(path string, maxLines int) (*ChunkResult, error) {
	path, err := s.textPathOrCurrent(path)
	if err != nil {
		return nil, err
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	lines, next, eof, err := readLinesFrom(f, 0, maxLines)
	if err != nil {
		return nil, err
	}
	return &ChunkResult{Lines: lines, NextStart: next, EOF: eof}, nil
}

func (s *Service) LoadNext(path string, afterPos int64, maxLines int) (*ChunkResult, error) {
	path, err := s.pathOrCurrent(path)
	if err != nil {
		return nil, err
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	lines, next, eof, err := readLinesFrom(f, afterPos, maxLines)
	if err != nil {
		return nil, err
	}
	return &ChunkResult{Lines: lines, NextStart: next, EOF: eof}, nil
}

func (s *Service) OpenLogFileLocation(path string) error {
	path, err := s.pathOrCurrent(path)
	if err != nil {
		return err
	}

	return explore.OpenDir(filepath.Dir(path))
}

func (s *Service) CountLines(path string) (int, error) {
	path, err := s.pathOrCurrent(path)
	if err != nil {
		return 0, err
	}

	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return 0, err
	}

	buf := make([]byte, 32*1024)
	total := 0
	var lastByte byte
	var haveByte bool

	for {
		n, readErr := f.Read(buf)
		if n > 0 {
			total += bytes.Count(buf[:n], []byte{'\n'})
			lastByte = buf[n-1]
			haveByte = true
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return total, readErr
		}
	}

	if info.Size() > 0 && haveByte && lastByte != '\n' {
		total++
	}

	return total, nil
}

func (s *Service) StartTail(path string) error {
	s.StopTail()

	path, err := s.SetCurrentFile(path)
	if err != nil {
		return err
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}

	offset, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		_ = f.Close()
		return err
	}
	_ = f.Close()

	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	tailCtx, cancel := context.WithCancel(ctx)

	s.mu.Lock()
	s.tailStop = cancel
	s.mu.Unlock()

	go s.tailFile(tailCtx, path, offset)
	return nil
}

func (s *Service) StopTail() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.tailStop != nil {
		s.tailStop()
		s.tailStop = nil
	}
}

func (s *Service) tailFile(ctx context.Context, path string, offset int64) {
	f, err := os.Open(path)
	if err != nil {
		logger.Error("開啟 log tail 失敗：%v", err)
		return
	}
	defer f.Close()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		logger.Error("設定 log tail 位置失敗：%v", err)
		return
	}

	reader := bufio.NewReaderSize(f, 256*1024)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		line, readErr := reader.ReadString('\n')
		if line != "" {
			s.emitTail(path, []string{strings.TrimRight(line, "\r\n")})
		}

		if readErr != nil {
			if readErr == io.EOF {
				time.Sleep(500 * time.Millisecond)
				continue
			}
			logger.Error("讀取 log tail 失敗：%v", readErr)
			return
		}
	}
}

func (s *Service) emitTail(path string, lines []string) {
	if len(lines) == 0 {
		return
	}

	emitterMu.RLock()
	current := emitter
	emitterMu.RUnlock()

	if current == nil {
		return
	}

	current.EmitLogTail(LogTailEvent{
		Path:      path,
		Lines:     lines,
		Timestamp: time.Now().Format("15:04:05"),
	})
}

func (s *Service) textPathOrCurrent(path string) (string, error) {
	if path == "" {
		s.mu.Lock()
		path = s.curFile
		s.mu.Unlock()
	}
	return s.resolveTextFile(path)
}

func (s *Service) pathOrCurrent(path string) (string, error) {
	if path == "" {
		s.mu.Lock()
		path = s.curFile
		s.mu.Unlock()
	}
	return s.resolveFile(path)
}

func (s *Service) resolveTextFile(path string) (string, error) {
	resolved, err := s.resolveFile(path)
	if err != nil {
		return "", err
	}
	if err := validateTextFile(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

func (s *Service) resolveFile(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("無效的檔案路徑")
	}

	if !filepath.IsAbs(path) {
		path = filepath.Join(s.dir, path)
	}
	path = filepath.Clean(path)

	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("所選路徑為資料夾，請選擇文字檔案")
	}

	return path, nil
}

func (s *Service) initialPickerDir() string {
	s.mu.Lock()
	cur := s.curFile
	dir := s.dir
	s.mu.Unlock()

	if cur != "" {
		parent := filepath.Dir(cur)
		if info, err := os.Stat(parent); err == nil && info.IsDir() {
			return parent
		}
	}
	if dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

func defaultFilePicker(initialDir string) (string, error) {
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", errors.New("目前環境不支援開啟系統檔案選擇視窗")
	}

	dialog := app.Dialog.OpenFile().
		SetTitle("選擇文字或日誌檔案").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AllowsOtherFileTypes(true).
		AddFilter("文字與日誌檔 (*.log;*.txt;*.out;*.err;*.json;*.ndjson;*.csv;*.md)", "*.log;*.txt;*.out;*.err;*.json;*.ndjson;*.csv;*.md;*.yml;*.yaml;*.xml;*.ini;*.conf").
		AddFilter("所有檔案 (*.*)", "*.*")

	if initialDir != "" {
		dialog.SetDirectory(initialDir)
	}
	if app.Window != nil {
		if win := app.Window.Current(); win != nil {
			dialog.AttachToWindow(win)
		} else if windows := app.Window.GetAll(); len(windows) > 0 {
			dialog.AttachToWindow(windows[0])
		}
	}

	return dialog.PromptForSingleSelection()
}

func isDialogCancelledError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "cancelled by user") || strings.Contains(msg, "canceled by user")
}

var unsupportedBinaryExtensions = map[string]struct{}{
	".gz":      {},
	".zip":     {},
	".tar":     {},
	".tgz":     {},
	".rar":     {},
	".7z":      {},
	".exe":     {},
	".dll":     {},
	".so":      {},
	".dylib":   {},
	".bin":     {},
	".pdf":     {},
	".png":     {},
	".jpg":     {},
	".jpeg":    {},
	".gif":     {},
	".webp":    {},
	".ico":     {},
	".mp3":     {},
	".mp4":     {},
	".db":      {},
	".sqlite":  {},
	".sqlite3": {},
}

// validateTextFile 透過副檔名與前段位元組檢查，避免誤載入壓縮或二進位檔案
func validateTextFile(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	if _, blocked := unsupportedBinaryExtensions[ext]; blocked {
		return errors.New("不支援二進位或壓縮檔案，請選擇純文字檔")
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	buf := make([]byte, binaryCheckBytes)
	n, readErr := f.Read(buf)
	if readErr != nil && readErr != io.EOF {
		return readErr
	}
	if n > 0 && bytes.IndexByte(buf[:n], 0) >= 0 {
		return errors.New("所選檔案疑似為二進位檔案，僅支援檢視純文字檔")
	}

	return nil
}

func readLinesFrom(f *os.File, start int64, maxLines int) (lines []string, next int64, eof bool, err error) {
	lines = []string{}
	if maxLines <= 0 {
		return lines, start, false, nil
	}

	if _, err = f.Seek(start, io.SeekStart); err != nil {
		return nil, start, false, err
	}

	reader := bufio.NewReaderSize(f, maxReadLineBytes)
	offset := start

	for len(lines) < maxLines {
		part, readErr := reader.ReadSlice('\n')
		if len(part) > 0 {
			offset += int64(len(part))
		}

		if readErr == bufio.ErrBufferFull {
			line := strings.TrimRight(string(part), "\r\n") + truncatedLineSuffix
			lines = append(lines, line)

			// 單行超過上限時跳過剩餘片段直到換行，保持 byte offset 正確以利接續分頁讀取
			for readErr == bufio.ErrBufferFull {
				var extra []byte
				extra, readErr = reader.ReadSlice('\n')
				offset += int64(len(extra))
			}
			if readErr != nil {
				if readErr == io.EOF {
					eof = true
					break
				}
				return lines, offset, false, readErr
			}
			continue
		}

		if len(part) > 0 {
			lines = append(lines, strings.TrimRight(string(part), "\r\n"))
		}

		if readErr != nil {
			if readErr == io.EOF {
				eof = true
				break
			}
			return lines, offset, false, readErr
		}
	}

	return lines, offset, eof, nil
}
