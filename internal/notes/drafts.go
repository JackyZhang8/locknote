package notes

import (
	"encoding/json"
	"errors"
)

type draftContent struct {
	ID string
	NoteContent
}

func (s *Service) SaveDraft(noteID, title, content string) error {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	return s.saveDraft(noteID, title, content)
}

func (s *Service) SaveConflictCopy(noteID, title, content string) error {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	if err := s.saveDraft(noteID, title, content); err != nil {
		return err
	}
	_, err := s.create(title, content, s.draftSession+":"+noteID)
	return err
}

func (s *Service) saveDraft(noteID, title, content string) error {
	key, err := s.getMasterKey()
	if err != nil {
		return err
	}
	defer clear(key)
	id := s.draftSession + ":" + noteID
	plain, err := json.Marshal(draftContent{ID: id, NoteContent: NoteContent{Title: title, Content: content}})
	if err != nil {
		return err
	}
	defer clear(plain)
	body, err := s.crypto.Encrypt(key, plain)
	if err != nil {
		return err
	}
	return s.db.SaveDraft(id, noteID, body)
}

func (s *Service) decodeDraft(id string, key, body []byte) (*Note, error) {
	plain, err := s.crypto.Decrypt(key, body)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	var draft draftContent
	if err := json.Unmarshal(plain, &draft); err != nil {
		return nil, err
	}
	if draft.ID != id {
		return nil, errors.New("草稿标识不匹配")
	}
	return &Note{ID: id, Title: draft.Title, Content: draft.Content}, nil
}

func (s *Service) DraftIDs() ([]string, error) {
	key, err := s.getMasterKey()
	if err != nil {
		return nil, err
	}
	clear(key)
	return s.db.DraftIDs()
}

func (s *Service) ListDrafts() ([]*Note, error) {
	key, err := s.getMasterKey()
	if err != nil {
		return nil, err
	}
	defer clear(key)
	rows, err := s.db.Drafts()
	if err != nil {
		return nil, err
	}
	drafts := make([]*Note, 0, len(rows))
	for _, row := range rows {
		note, err := s.decodeDraft(row.ID, key, row.Body)
		if err != nil {
			return nil, err
		}
		drafts = append(drafts, note)
	}
	return drafts, nil
}

func (s *Service) RecoverDraft(id string) error {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	key, err := s.getMasterKey()
	if err != nil {
		return err
	}
	defer clear(key)
	body, err := s.db.DraftBody(id)
	if err != nil {
		return err
	}
	draft, err := s.decodeDraft(id, key, body)
	if err != nil {
		return err
	}
	_, err = s.create(draft.Title, draft.Content, id)
	return err
}
