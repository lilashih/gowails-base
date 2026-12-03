// Package pm2 實作 project.json 中 type="pm2" 的專案 runner。
//
// pm2 runner 適合交由 PM2 管理的 Node.js、前端開發伺服器，或其他可透過 pm2 start / stop 控制的常駐服務。
// 它內嵌 runner.Command，因此 Install、Start、Stop 都沿用共用的 command 行為：
//   - Install 會在新 console 視窗執行 config.install。
//   - Start 會執行 config.start，等待該指令結束後，再透過 PM2 檢查服務是否已經 online。
//   - Stop 會執行 config.stop，等待該指令結束後，再透過 PM2 檢查服務是否已經停止。
//
// CheckRunning 是 pm2 runner 自己負責的部分。它會執行 "pm2 jlist"，取得 PM2 process JSON 後，
// 用 config.key 對應 process name，並以 pm2_env.status == "online" 判斷是否執行中。
// 因此 config.key 必須和 PM2 裡的 process name 一致，也就是 pm2 start 時 --name 指定的名稱。
// 若 PM2 不在 PATH，CheckRunning 會回傳 false 並記錄錯誤。
package pm2

import (
	"encoding/json"
	"fmt"
	"gbase/src/cmd/shell"
	"gbase/src/logger"
	"gbase/src/service/panel/project/runner"
	"strings"
)

type Runner struct {
	*runner.Command
}

type process struct {
	Name   string `json:"name"`
	PID    int    `json:"pid"`
	PM2Env struct {
		Status      string `json:"status"`
		RestartTime int    `json:"restart_time"`
		ExitCode    int    `json:"exit_code"`
	} `json:"pm2_env"`
}

func New(config runner.Config, path string) *Runner {
	return &Runner{
		Command: runner.NewCommand(config, path),
	}
}

func (r *Runner) CheckRunning() bool {
	online, _ := r.InspectStatus()
	return online
}

// InspectStatus 檢查 PM2 服務是否為 online，並回傳詳細狀態描述供 log 紀錄。
func (r *Runner) InspectStatus() (bool, string) {
	online, detail, err := inspectServiceStatus(r.Config.Key, r.Path)
	if err != nil {
		logger.Warn("檢查 pm2 服務 %s 是否啟用失敗：%v", r.Config.Title, err)
		return false, fmt.Sprintf("pm2 狀態查詢失敗 (%v)", err)
	}

	return online, detail
}

func isServiceOnline(service string, cmdDir string) (bool, error) {
	online, _, err := inspectServiceStatus(service, cmdDir)
	return online, err
}

func inspectServiceStatus(service string, cmdDir string) (bool, string, error) {
	const commandLine = "pm2 jlist"

	data, err := shell.RunGetOutput(commandLine, cmdDir)
	if err != nil {
		return false, "", fmt.Errorf("%s: %v", commandLine, err)
	}

	online, detail, err := parseServiceStatusDetail(data, service)
	if err != nil {
		return false, "", fmt.Errorf("%s: %v", commandLine, err)
	}

	return online, detail, nil
}

func parseServiceStatus(data string, service string) (bool, error) {
	online, _, err := parseServiceStatusDetail(data, service)
	return online, err
}

func parseServiceStatusDetail(data string, service string) (bool, string, error) {
	data = cleanJSONOutput(data)

	var processes []process
	if err := json.Unmarshal([]byte(data), &processes); err != nil {
		return false, "", fmt.Errorf("解析 JSON 失敗: %w", err)
	}

	for _, proc := range processes {
		if proc.Name == service {
			status := strings.TrimSpace(proc.PM2Env.Status)
			if status == "" {
				status = "unknown"
			}
			detail := fmt.Sprintf(
				"pm2 name=%s, status=%s, pid=%d, restarts=%d, exit_code=%d",
				proc.Name,
				status,
				proc.PID,
				proc.PM2Env.RestartTime,
				proc.PM2Env.ExitCode,
			)
			return status == "online", detail, nil
		}
	}

	return false, fmt.Sprintf("pm2 清單中找不到服務 name=%s", service), nil
}

// pm2 jlist 的輸出有時會夾帶額外文字或日誌，把其中的 JSON 陣列（[...]）擷取出來
func cleanJSONOutput(data string) string {
	start := strings.Index(data, "[")
	end := strings.LastIndex(data, "]")
	if start >= 0 && end > start {
		return data[start : end+1]
	}

	return data
}
