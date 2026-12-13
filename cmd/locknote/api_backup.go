//  https://github.com/JackyZhang8/locknote
//  一个简单、可靠、离线优先的桌面加密笔记软件。
//  A simple, reliable, offline-first encrypted note-taking desktop app.

package main

import (
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) AutomaticBackupEnabled() (bool, error) {
	vault, err := a.coreOrErr()
	if err != nil {
		return false, err
	}
	return vault.AutomaticBackupEnabled()
}

func (a *App) SetAutomaticBackup(enabled bool) error {
	vault, err := a.coreOrErr()
	if err != nil {
		return err
	}
	return vault.SetAutomaticBackup(enabled)
}

func (a *App) RunAutomaticBackup() error {
	vault, err := a.coreOrErr()
	if err != nil {
		return err
	}
	created, err := vault.RunAutomaticBackup(time.Now())
	if created || err != nil {
		a.diagnostics.record("daily", err == nil)
	}
	return err
}

func (a *App) CreateBackup() (string, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return "", coreErr
	}

	a.UpdateActivity()

	savePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "保存备份文件",
		DefaultFilename: "LockNote.app-backup.zip",
		Filters: []runtime.FileFilter{
			{DisplayName: "ZIP 文件", Pattern: "*.zip"},
		},
	})
	if err != nil {
		return "", err
	}
	if savePath == "" {
		return "", nil
	}

	err = c.Backup().CreateBackupWithProgress(savePath, a.maintenanceProgress("backup"))
	a.diagnostics.record("createBackup", err == nil)
	if err != nil {
		return "", err
	}

	return savePath, nil
}

func (a *App) RestoreBackup() (bool, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return false, coreErr
	}

	a.UpdateActivity()

	openPath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择备份文件",
		Filters: []runtime.FileFilter{
			{DisplayName: "ZIP 文件", Pattern: "*.zip"},
		},
	})
	if err != nil || openPath == "" {
		return false, err
	}

	err = c.RestoreBackup(openPath)
	a.diagnostics.record("restoreBackup", err == nil)
	return err == nil, err
}

func (a *App) ImportBackupWithKey(dataKey string) (int, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return 0, coreErr
	}

	a.UpdateActivity()

	openPath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择要导入的备份文件",
		Filters: []runtime.FileFilter{
			{DisplayName: "ZIP 文件", Pattern: "*.zip"},
		},
	})
	if err != nil {
		return 0, err
	}
	if openPath == "" {
		return 0, nil
	}

	count, err := c.Notes().ImportFromBackup(openPath, dataKey)
	a.diagnostics.record("importBackup", err == nil)
	return count, err
}
