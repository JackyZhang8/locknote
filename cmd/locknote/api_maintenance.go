//  https://github.com/JackyZhang8/locknote
//  一个简单、可靠、离线优先的桌面加密笔记软件。
//  A simple, reliable, offline-first encrypted note-taking desktop app.

package main

import (
	"locknote/internal/notes"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) UnusedImages() ([]string, error) {
	core, err := a.coreOrErr()
	if err != nil {
		return nil, err
	}
	a.UpdateActivity()
	return core.Notes().UnusedImages()
}

func (a *App) maintenanceProgress(action string) func(int) {
	var last time.Time
	return func(done int) {
		if time.Since(last) >= 150*time.Millisecond {
			last = time.Now()
			runtime.EventsEmit(a.ctx, "maintenance:progress", action, done)
		}
	}
}

func (a *App) OrphanThumbnails(remove bool) (int, error) {
	vault, err := a.coreOrErr()
	if err != nil {
		return 0, err
	}
	a.UpdateActivity()
	return vault.Attachments().OrphanThumbnails(remove)
}

func (a *App) MaintainDatabase(compact bool) (int64, error) {
	vault, err := a.coreOrErr()
	if err != nil {
		return 0, err
	}
	a.UpdateActivity()
	return vault.MaintainDatabase(compact)
}

func (a *App) CheckHealth() (notes.HealthReport, error) {
	core, err := a.coreOrErr()
	if err != nil {
		return notes.HealthReport{}, err
	}
	a.UpdateActivity()
	report, err := core.Notes().CheckHealthWithProgress(a.maintenanceProgress("health"))
	a.diagnostics.record("health", err == nil && report.DatabaseOK && report.Missing+report.Damaged+report.BrokenLinks == 0)
	return report, err
}
