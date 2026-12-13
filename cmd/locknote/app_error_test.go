package main

import (
	"errors"
	"fmt"
	"locknote/internal/apperror"
	"locknote/internal/backup"
	"locknote/internal/core"
	"testing"
)

func TestDesktopErrorCompatibility(t *testing.T) {
	app := &App{}
	_, notReady := app.coreOrErr()
	for _, item := range []struct {
		err        error
		code, text string
	}{
		{notReady, "APP_NOT_READY", "应用尚未就绪，请稍候重试"},
		{core.ErrVaultBusy, "VAULT_BUSY", "该密码库已由其他实例打开，请先关闭该实例"},
		{backup.ErrLowSpace, "LOW_SPACE", "磁盘可用空间不足，请释放空间后重试"},
		{errors.New("legacy error"), "", "legacy error"},
	} {
		if apperror.CodeOf(item.err) != item.code || item.err.Error() != item.text || formatAppError(item.err) != item.text {
			t.Errorf("unexpected transport for %s", item.code)
		}
	}
	app.coreReady = make(chan struct{})
	app.coreInitErr = fmt.Errorf("private: %w", core.ErrVaultBusy)
	close(app.coreReady)
	if app.GetStartupError() != core.ErrVaultBusy.Error() || !errors.Is(app.coreInitErr, core.ErrVaultBusy) {
		t.Fatal("startup error leaked context or lost identity")
	}
}

func TestLockedRestoreCompatibility(t *testing.T) {
	for _, err := range []error{new(core.Core).RestoreBackup(""), new(backup.Service).RestoreBackup("", nil, nil)} {
		if !errors.Is(err, apperror.ErrNotUnlocked) || err.Error() != "请先解锁" || apperror.CodeOf(err) != "NOT_UNLOCKED" {
			t.Fatal("locked restore changed behavior")
		}
	}
}
