package project

import (
	"gbase/src/service/panel/project/exe"
	"gbase/src/service/panel/project/pm2"
	"gbase/src/service/panel/project/runner"
	"time"
)

var (
	waitStateTimeout      = 3 * time.Second
	waitStatePollInterval = 250 * time.Millisecond
	startStabilityDelay   = 500 * time.Millisecond
)

type serviceRunner interface {
	Install() error
	Start(func(expected bool) bool) error
	Stop(func(expected bool) bool) error
	CheckRunning() bool
	InspectStatus() (bool, string)
}

func buildProject(config ProjectConfig, path string) *Project {
	runner := newServiceRunner(config, path)
	if runner == nil {
		return nil
	}

	p := &Project{
		Config: config,
		Path:   path,
	}

	p.Install = runner.Install
	p.InspectStatus = func() (bool, string) {
		running, detail := runner.InspectStatus()
		p.Running = running
		return running, detail
	}
	p.CheckRunning = func() {
		if p.InspectStatus != nil {
			p.InspectStatus()
			return
		}
		p.Running = runner.CheckRunning()
	}
	p.Start = func() error {
		return runner.Start(func(expected bool) bool {
			waitForRunningState(p, expected)
			return p.Running
		})
	}
	p.Stop = func() error {
		return runner.Stop(func(expected bool) bool {
			waitForRunningState(p, expected)
			return p.Running
		})
	}

	return p
}

func newServiceRunner(config ProjectConfig, path string) serviceRunner {
	runnerConfig := runner.Config{
		Title:   config.Title,
		Key:     config.Key,
		Install: config.Install,
		Start:   config.Start,
		Stop:    config.Stop,
	}

	switch config.Type {
	case "pm2":
		return pm2.New(runnerConfig, path)
	case "exe":
		return exe.New(runnerConfig, path)
	default:
		return nil
	}
}

// 啟動或停止時等待目標狀態達成；若為啟動（expected=true），達成後會再延遲檢查一次確認程序穩定未秒退
func waitForRunningState(p *Project, expected bool) {
	deadline := time.Now().Add(waitStateTimeout)

	for {
		p.CheckRunning()
		if p.Running == expected {
			if expected && startStabilityDelay > 0 {
				time.Sleep(startStabilityDelay)
				p.CheckRunning()
			}
			return
		}
		if time.Now().After(deadline) {
			return
		}

		time.Sleep(waitStatePollInterval)
	}
}
