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

	"locknote/internal/apperror"
)

type imageFingerprint struct {
	cipherHash [sha256.Size]byte
	digest     string
}

type HealthReport struct {
	reusedImages int
	DatabaseOK   bool `json:"databaseOK"`
	Notes        int  `json:"notes"`
	History      int  `json:"history"`
	Images       int  `json:"images"`
	Missing      int  `json:"missing"`
	Damaged      int  `json:"damaged"`
	BrokenLinks  int  `json:"brokenLinks"`
}

func (s *Service) CheckHealth() (HealthReport, error) {
	return s.CheckHealthWithProgress(nil)
}

func (s *Service) CheckHealthWithProgress(progress func(int)) (HealthReport, error) {
	s.db.Files.RLock()
	defer s.db.Files.RUnlock()
	return s.scanHealth(make(map[string]bool), progress)
}

func collectLinks(links map[string]bool, content string) {
	for _, uri := range attachmentURI.FindAllString(content, -1) {
		links[strings.TrimPrefix(uri, attachmentPrefix)] = true
	}
}

func (s *Service) UnusedImages() ([]string, error) {
	s.db.Files.RLock()
	defer s.db.Files.RUnlock()
	links := make(map[string]bool)
	report, err := s.scanHealth(links, nil)
	if err != nil {
		return nil, err
	}
	if !report.DatabaseOK || report.Missing+report.Damaged > 0 {
		return nil, errors.New("无法完整检查图片引用，请先检查数据健康状况")
	}
	drafts, err := s.ListDrafts()
	if err != nil {
		return nil, err
	}
	for _, draft := range drafts {
		collectLinks(links, draft.Content)
	}
	items, err := s.db.ListAttachments()
	if err != nil {
		return nil, err
	}
	unused := make([]string, 0)
	for _, item := range items {
		if !links[item.ID] && item.ReferenceCount == 0 {
			unused = append(unused, item.ID)
		}
	}
	return unused, nil
}

func (s *Service) scanHealth(links map[string]bool, progress func(int)) (HealthReport, error) {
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
	s.mu.RLock()
	previous := s.verifiedImages
	s.mu.RUnlock()
	images := make(map[string]imageFingerprint)
	err = s.db.VisitContent(func(kind, id, path, digest string) error {
		s.mu.RLock()
		unlocked := bytes.Equal(s.masterKey, key)
		s.mu.RUnlock()
		if !unlocked {
			return apperror.ErrNotUnlocked
		}
		switch kind {
		case "image":
			report.Images++
		case "history":
			report.History++
		default:
			report.Notes++
		}
		if progress != nil {
			defer progress(report.Images + report.Notes + report.History)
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
		var fingerprint imageFingerprint
		if kind == "image" {
			fingerprint = imageFingerprint{sha256.Sum256(raw), digest}
			if cached, ok := previous[id]; ok && cached == fingerprint {
				images[id] = cached
				report.reusedImages++
				return nil
			}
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
			images[id] = fingerprint
			return nil
		}
		var content NoteContent
		if json.Unmarshal(plain, &content) != nil {
			report.Damaged++
			return nil
		}
		collectLinks(links, content.Content)
		return nil
	})
	if err != nil {
		return report, err
	}
	for id := range links {
		if _, ok := images[id]; !ok {
			report.BrokenLinks++
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !bytes.Equal(s.masterKey, key) {
		return HealthReport{}, apperror.ErrNotUnlocked
	}
	s.verifiedImages = images
	return report, nil
}
