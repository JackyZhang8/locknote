package core

import (
	"locknote/internal/fsutil"
	"os"
	"path/filepath"
	"time"
)

func (vault *Core) AutomaticBackupEnabled() (bool, error) {
	data, err := os.ReadFile(filepath.Join(vault.dataDir, "daily.enabled"))
	if os.IsNotExist(err) {
		return false, nil
	}
	return string(data) == "1", err
}

func (vault *Core) SetAutomaticBackup(enabled bool) error {
	vault.dailyMu.Lock()
	defer vault.dailyMu.Unlock()
	if !vault.IsUnlocked() {
		return os.ErrPermission
	}
	value := "0"
	if enabled {
		value = "1"
	}
	return fsutil.WriteFileAtomic(filepath.Join(vault.dataDir, "daily.enabled"), []byte(value), 0600)
}

func (vault *Core) RunAutomaticBackup(now time.Time) (bool, error) {
	vault.dailyMu.Lock()
	defer vault.dailyMu.Unlock()
	if !vault.IsUnlocked() {
		return false, nil
	}
	enabled, err := vault.AutomaticBackupEnabled()
	if err != nil || !enabled {
		return false, err
	}
	return vault.backupService.CreateDaily(now)
}
