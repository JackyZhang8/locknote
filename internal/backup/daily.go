package backup

import (
	"archive/zip"
	"locknote/internal/apperror"
	"os"
	"path/filepath"
	"time"
)

const dailyMarker = "LockNote:daily:v1"

func (service *Service) CreateDaily(now time.Time) (bool, error) {
	dir := filepath.Join(service.dataDir, "auto-backups")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return false, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, apperror.New(apperror.CodeBackupDirectory, "invalid backup directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	const layout = "LockNote-2006-01-02.zip"
	today := now.Format(layout)
	var previous []string
	for _, entry := range entries {
		name := entry.Name()
		if _, err := time.Parse(layout, name); err != nil {
			continue
		}
		path := filepath.Join(dir, name)
		if entry.Type().IsRegular() {
			archive, err := zip.OpenReader(path)
			if err == nil {
				managed := archive.Comment == dailyMarker
				archive.Close()
				if managed {
					if name == today {
						return false, nil
					}
					previous = append(previous, path)
					continue
				}
			}
		}
		if name == today {
			return false, os.ErrExist
		}
	}
	_, count, err := service.db.ListNotesPaginated(1, 0)
	if err != nil || count == 0 {
		return false, err
	}
	if err := service.createBackup(filepath.Join(dir, today), dailyMarker, nil); err != nil {
		return false, err
	}
	for len(previous) > 6 {
		if err := os.Remove(previous[0]); err != nil {
			return true, err
		}
		previous = previous[1:]
	}
	return true, nil
}
