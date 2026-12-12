package notes

import (
	"encoding/json"
	"locknote/internal/database"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func (s *Service) listTitlePreview(meta *database.NoteMeta, key []byte) (string, string, bool) {
	title, preview := "", ""
	fallback := meta.EncryptedTitle == nil
	if meta.EncryptedTitle != nil {
		decrypted, err := s.crypto.Decrypt(key, meta.EncryptedTitle)
		if err != nil {
			fallback = true
		} else {
			title = string(decrypted)
		}
	}
	if meta.EncryptedPreview != nil {
		if decrypted, err := s.crypto.Decrypt(key, meta.EncryptedPreview); err == nil {
			preview = string(decrypted)
		}
	}
	if !fallback {
		return title, preview, true
	}
	ciphertext, err := os.ReadFile(filepath.Join(s.dataDir, meta.CipherPath))
	if err != nil {
		log.Printf("failed to read note file %s: %v", meta.ID, err)
		return "", "", false
	}
	plaintext, err := s.crypto.Decrypt(key, ciphertext)
	if err != nil {
		log.Printf("failed to decrypt note %s: %v", meta.ID, err)
		return "", "", false
	}
	var noteContent NoteContent
	if err := json.Unmarshal(plaintext, &noteContent); err != nil {
		log.Printf("failed to unmarshal note %s: %v", meta.ID, err)
		return "", "", false
	}
	return noteContent.Title, s.extractPreview(noteContent.Content), true
}

func (s *Service) noteFromMeta(meta *database.NoteMeta, key []byte, dbTags []*database.Tag) (*Note, bool) {
	title, preview, ok := s.listTitlePreview(meta, key)
	if !ok {
		return nil, false
	}
	tags := make([]Tag, len(dbTags))
	for i, tag := range dbTags {
		tags[i] = Tag{ID: tag.ID, Name: tag.Name, Color: tag.Color}
	}
	return &Note{
		ID:         meta.ID,
		Title:      title,
		Content:    preview,
		CreatedAt:  formatTime(meta.CreatedAt),
		UpdatedAt:  formatTime(meta.UpdatedAt),
		Pinned:     meta.Pinned,
		DeletedAt:  formatTimePtr(meta.DeletedAt),
		NotebookID: meta.NotebookID,
		Tags:       tags,
	}, true
}

const previewMaxRunes = 200

func (s *Service) extractPreview(content string) string {
	count := 0
	for offset := range content {
		if count == previewMaxRunes {
			return strings.Clone(content[:offset])
		}
		count++
	}
	return content
}

func (s *Service) List() ([]*Note, error) {
	result, err := s.ListWithStatus()
	if err != nil {
		return nil, err
	}
	return result.Notes, nil
}

// ListWithStatus 与 List 相同，但额外返回无法解密的笔记数量。
// 无法解密的笔记不会出现在列表中，调用方应把 Undecryptable 明确告知用户，
// 避免密文损坏时笔记静默消失。
func (s *Service) ListWithStatus() (*ListResult, error) {
	s.db.Files.RLock()
	defer s.db.Files.RUnlock()
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return nil, err
	}

	metas, err := s.db.ListNotes(false)
	if err != nil {
		return nil, err
	}

	// Batch fetch all tags to avoid N+1 queries
	noteIDs := make([]string, len(metas))
	for i, meta := range metas {
		noteIDs[i] = meta.ID
	}
	tagsByNoteID, _ := s.db.GetNoteTagsBatch(noteIDs)

	notes := make([]*Note, 0, len(metas))
	undecryptable := 0
	for _, meta := range metas {
		if note, ok := s.noteFromMeta(meta, key, tagsByNoteID[meta.ID]); ok {
			notes = append(notes, note)
			continue
		}
		undecryptable++
	}

	return &ListResult{Notes: notes, Total: len(metas), Undecryptable: undecryptable}, nil
}

type ListResult struct {
	Notes []*Note `json:"notes"`
	Total int     `json:"total"`
	// Undecryptable 是本页中无法解密的笔记数量（密文损坏或密钥不匹配）。
	Undecryptable int `json:"undecryptable"`
}

func (s *Service) ListPaginated(limit, offset int) (*ListResult, error) {
	s.db.Files.RLock()
	defer s.db.Files.RUnlock()
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return nil, err
	}

	metas, total, err := s.db.ListNotesPaginated(limit, offset)
	if err != nil {
		return nil, err
	}

	// Batch fetch all tags to avoid N+1 queries
	noteIDs := make([]string, len(metas))
	for i, meta := range metas {
		noteIDs[i] = meta.ID
	}
	tagsByNoteID, _ := s.db.GetNoteTagsBatch(noteIDs)

	notes := make([]*Note, 0, len(metas))
	undecryptable := 0
	for _, meta := range metas {
		if note, ok := s.noteFromMeta(meta, key, tagsByNoteID[meta.ID]); ok {
			notes = append(notes, note)
			continue
		}
		undecryptable++
	}

	return &ListResult{Notes: notes, Total: total, Undecryptable: undecryptable}, nil
}

func (s *Service) ListDeleted() ([]*Note, error) {
	s.db.Files.RLock()
	defer s.db.Files.RUnlock()
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return nil, err
	}

	metas, err := s.db.ListDeletedNotes()
	if err != nil {
		return nil, err
	}

	notes := make([]*Note, 0, len(metas))
	for _, meta := range metas {
		if note, ok := s.noteFromMeta(meta, key, nil); ok {
			notes = append(notes, note)
		}
	}

	return notes, nil
}
