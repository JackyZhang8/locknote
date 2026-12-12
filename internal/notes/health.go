package notes

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type HealthReport struct {
	DatabaseOK  bool `json:"databaseOK"`
	Notes       int  `json:"notes"`
	History     int  `json:"history"`
	Images      int  `json:"images"`
	Missing     int  `json:"missing"`
	Damaged     int  `json:"damaged"`
	BrokenLinks int  `json:"brokenLinks"`
}

func (s *Service) CheckHealth() (HealthReport, error) {
	s.db.Files.RLock()
	defer s.db.Files.RUnlock()
	var report HealthReport
	key, err := s.getMasterKey()
	if err != nil {
		return report, err
	}
	defer clear(key)
	report.DatabaseOK, err = s.db.CheckIntegrity()
	if err != nil {
		return report, err
	}
	links := make(map[string]bool)
	images := make(map[string]bool)
	err = s.db.VisitContent(func(kind, id, path, digest string) error {
		s.mu.RLock()
		unlocked := bytes.Equal(s.masterKey, key)
		s.mu.RUnlock()
		if !unlocked {
			return errors.New("not unlocked")
		}
		switch kind {
		case "image":
			report.Images++
		case "history":
			report.History++
		default:
			report.Notes++
		}
		if !filepath.IsLocal(path) {
			report.Damaged++
			return nil
		}
		raw, err := os.ReadFile(filepath.Join(s.dataDir, path))
		if os.IsNotExist(err) {
			report.Missing++
			return nil
		}
		if err != nil {
			return err
		}
		plain, err := s.crypto.Decrypt(key, raw)
		if err != nil {
			report.Damaged++
			return nil
		}
		defer clear(plain)
		if kind == "image" {
			if digest != "" && fmt.Sprintf("%x", sha256.Sum256(plain)) != digest {
				report.Damaged++
				return nil
			}
			images[id] = true
			return nil
		}
		var content NoteContent
		if json.Unmarshal(plain, &content) != nil {
			report.Damaged++
			return nil
		}
		for _, uri := range attachmentURI.FindAllString(content.Content, -1) {
			links[strings.TrimPrefix(uri, attachmentPrefix)] = true
		}
		return nil
	})
	if err != nil {
		return report, err
	}
	for id := range links {
		if !images[id] {
			report.BrokenLinks++
		}
	}
	return report, nil
}
