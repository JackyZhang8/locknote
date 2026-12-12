package notes

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"locknote/internal/database"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

func newIndex() database.BackupIndex {
	return database.BackupIndex{Notes: map[string]*database.NoteMeta{}, Images: map[string]*database.AttachmentMeta{}, Links: map[string][]string{}}
}

func (s *Service) ExportBackupIndex() ([]byte, error) {
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return nil, err
	}
	index := newIndex()
	entries, err := s.db.ListNotes(true)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		entry.NotebookID, entry.EncryptedTitle, entry.EncryptedPreview = nil, nil, nil
		index.Notes[entry.ID] = entry
		versions, err := s.db.GetNoteHistory(entry.ID)
		if err != nil {
			return nil, err
		}
		index.History = append(index.History, versions...)
	}
	for _, list := range []func() ([]*database.AttachmentMeta, error){s.db.ListAttachments, s.db.ListDeletedAttachments} {
		images, err := list()
		if err != nil {
			return nil, err
		}
		for _, picture := range images {
			index.Images[picture.ID] = picture
		}
	}
	data, err := json.Marshal(index)
	if err != nil {
		return nil, err
	}
	return s.crypto.Encrypt(key, data)
}

func (s *Service) RestoreBackupIndex(root string, key []byte) error {
	saved, index := newIndex(), newIndex()
	read := func(path string) ([]byte, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return s.crypto.Decrypt(key, data)
	}
	data, err := read(filepath.Join(root, "backup-index.enc"))
	if err == nil {
		if err := json.Unmarshal(data, &saved); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	now := time.Now()
	versions := map[string]string{}
	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || filepath.Ext(path) != ".enc" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		kind, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		if kind != "notes" && kind != "attachments" && kind != "history" {
			return nil
		}
		plain, err := read(path)
		if err != nil {
			return err
		}
		if kind == "attachments" && strings.HasSuffix(path, ".thumb.enc") {
			return nil
		}
		id := strings.TrimSuffix(info.Name(), ".enc")
		if _, err := uuid.Parse(id); err != nil {
			return fmt.Errorf("invalid backup ID: %s", id)
		}
		switch kind {
		case "notes":
			var content NoteContent
			if err := json.Unmarshal(plain, &content); err != nil {
				return err
			}
			note := saved.Notes[id]
			if note == nil {
				note = &database.NoteMeta{CreatedAt: now, UpdatedAt: now}
			}
			note.ID, note.CipherPath = id, rel
			note.EncryptedTitle, err = s.crypto.Encrypt(key, []byte(content.Title))
			if err != nil {
				return err
			}
			note.EncryptedPreview, err = s.crypto.Encrypt(key, []byte(s.extractPreview(content.Content)))
			if err != nil {
				return err
			}
			index.Notes[id] = note
			index.Links[id] = nil
			for _, uri := range attachmentURI.FindAllString(content.Content, -1) {
				index.Links[id] = append(index.Links[id], strings.TrimPrefix(uri, attachmentPrefix))
			}
		case "history":
			versions[id] = rel
		case "attachments":
			picture := saved.Images[id]
			if picture == nil {
				config, format, err := image.DecodeConfig(bytes.NewReader(plain))
				if err != nil {
					return err
				}
				picture = &database.AttachmentMeta{OriginalName: id + "." + format, MIMEType: "image/" + format, Width: config.Width, Height: config.Height, CreatedAt: now, UpdatedAt: now}
			}
			picture.ID, picture.CipherPath, picture.Size, picture.SHA256 = id, rel, int64(len(plain)), fmt.Sprintf("%x", sha256.Sum256(plain))
			index.Images[id] = picture
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(saved.Notes) > len(index.Notes) || len(saved.Images) > len(index.Images) {
		return errors.New("备份文件不完整")
	}
	for _, version := range saved.History {
		if version == nil || versions[version.ID] == "" || index.Notes[version.NoteID] == nil {
			return errors.New("备份历史记录不完整")
		}
		version.CipherPath = versions[version.ID]
		index.History = append(index.History, version)
	}
	return s.db.RestoreIndex(index)
}
