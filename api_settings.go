//  https://github.com/JackyZhang8/locknote
//  一个简单、可靠、离线优先的桌面加密笔记软件。
//  A simple, reliable, offline-first encrypted note-taking desktop app.

package main

import "locknote/internal/database"

func (a *App) GetSettings() (*database.Settings, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	return c.GetSettings()
}

func (a *App) UpdateSettings(autoLockMinutes int, lockOnMinimize, lockOnSleep bool) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	settings := &database.Settings{
		AutoLockMinutes: autoLockMinutes,
		LockOnMinimize:  lockOnMinimize,
		LockOnSleep:     lockOnSleep,
	}
	return c.UpdateSettings(settings)
}
