package notes

import (
	"encoding/json"
	"errors"
	"locknote/internal/database"
	"os"
	"path/filepath"
	"time"
)

const (
	historyMinInterval = 5 * time.Minute
	historyMaxCount    = 20
	historyMaxBytes    = 128 << 20
)

func (s *Service) pruneHistory(versions []*database.NoteHistory, budget int64) error {
	keep := 0
	for index, item := range versions {
		if len(item.ID) < 2 || !filepath.IsLocal(item.ID[:2]) || filepath.Clean(item.CipherPath) != s.buildCipherPath("history", item.ID) || filepath.Base(item.ID) != item.ID {
			return errors.New("无效的历史版本路径")
		}
		info, err := os.Lstat(filepath.Join(s.dataDir, item.CipherPath))
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("无效的历史版本文件")
		}
		if index == 0 || (keep == index && keep < historyMaxCount && info.Size() <= budget) {
			keep++
			budget -= info.Size()
		}
	}
	for index := len(versions) - 1; index >= keep; index-- {
		item := versions[index]
		path := filepath.Join(s.dataDir, item.CipherPath)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		err = s.db.ChangeFiles(map[string][]byte{item.CipherPath: data}, func() error {
			if err := os.Remove(path); err != nil {
				return err
			}
			return s.db.DeleteSingleHistory(item.ID)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) GetHistory(noteID string) ([]*Note, error) {
	s.db.Files.RLock()
	defer s.db.Files.RUnlock()
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return nil, err
	}

	history, err := s.db.GetNoteHistory(noteID)
	if err != nil {
		return nil, err
	}

	notes := make([]*Note, 0, len(history))
	for _, h := range history {
		fullPath := filepath.Join(s.dataDir, h.CipherPath)
		ciphertext, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}

		plaintext, err := s.crypto.Decrypt(key, ciphertext)
		if err != nil {
			continue
		}

		var noteContent NoteContent
		if err := json.Unmarshal(plaintext, &noteContent); err != nil {
			continue
		}

		notes = append(notes, &Note{
			ID:        h.ID,
			Title:     noteContent.Title,
			Content:   noteContent.Content,
			CreatedAt: formatTime(h.CreatedAt),
			UpdatedAt: formatTime(h.CreatedAt),
			Tags:      []Tag{},
		})
	}

	return notes, nil
}

func (s *Service) RestoreFromHistory(noteID, historyID string) (*Note, error) {
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return nil, err
	}

	history, err := s.db.GetNoteHistory(noteID)
	if err != nil {
		return nil, err
	}

	var targetHistory *database.NoteHistory
	for _, h := range history {
		if h.ID == historyID {
			targetHistory = h
			break
		}
	}

	if targetHistory == nil {
		return nil, errors.New("history not found")
	}

	fullPath := filepath.Join(s.dataDir, targetHistory.CipherPath)
	ciphertext, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, err
	}

	plaintext, err := s.crypto.Decrypt(key, ciphertext)
	if err != nil {
		return nil, err
	}

	var noteContent NoteContent
	if err := json.Unmarshal(plaintext, &noteContent); err != nil {
		return nil, err
	}

	return s.Update(noteID, noteContent.Title, noteContent.Content)
}
