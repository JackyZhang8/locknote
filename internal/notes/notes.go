// https://github.com/JackyZhang8/locknote
// 一个简单、可靠、离线优先的桌面加密笔记软件。
// A simple, reliable, offline-first encrypted note-taking desktop app.
package notes

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"locknote/internal/apperror"
	"locknote/internal/crypto"
	"locknote/internal/database"
	"locknote/internal/fsutil"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Service struct {
	verifiedImages map[string]imageFingerprint
	searchID       string
	stopSearch     context.CancelFunc
	draftSession   string
	db             *database.DB
	dataDir        string
	crypto         *crypto.Service
	masterKey      []byte
	mu             sync.RWMutex
	cacheMu        sync.Mutex
	// contentCache 是解密后正文的 LRU 缓存，用于加速列表与搜索。
	contentCache map[string]*list.Element
	cacheOrder   *list.List
	cacheBytes   int
}

type Note struct {
	Revision   string  `json:"revision,omitempty"`
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Content    string  `json:"content"`
	CreatedAt  string  `json:"createdAt"`
	UpdatedAt  string  `json:"updatedAt"`
	Pinned     bool    `json:"pinned"`
	DeletedAt  *string `json:"deletedAt,omitempty"`
	NotebookID *string `json:"notebookId,omitempty"`
	Tags       []Tag   `json:"tags"`
}

func formatTime(t time.Time) string {
	return t.Format(time.RFC3339Nano)
}

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.RFC3339Nano)
	return &s
}

type Tag struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type NoteContent struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

var ErrEditConflict = apperror.ErrEditConflict

func (content NoteContent) revision() string {
	hash := sha256.New()
	fmt.Fprintf(hash, "%d:", len(content.Title))
	io.WriteString(hash, content.Title)
	io.WriteString(hash, content.Content)
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func NewService(db *database.DB, dataDir string) *Service {
	return &Service{
		draftSession: uuid.NewString(),
		db:           db,
		dataDir:      dataDir,
		crypto:       crypto.NewService(),
		contentCache: make(map[string]*list.Element),
		cacheOrder:   list.New(),
	}
}

func (s *Service) SetMasterKey(key []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.verifiedImages = nil
	if s.stopSearch != nil {
		s.stopSearch()
		s.stopSearch = nil
	}
	s.ClearContentCache()
	if s.masterKey != nil {
		for i := range s.masterKey {
			s.masterKey[i] = 0
		}
	}
	s.masterKey = append([]byte(nil), key...)
}

func (s *Service) getMasterKey() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.masterKey == nil {
		return nil, apperror.ErrNotUnlocked
	}
	return append([]byte(nil), s.masterKey...), nil
}

func (s *Service) Create(title, content string) (*Note, error) {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	return s.create(title, content, "")
}

func (s *Service) create(title, content, recoveredDraft string) (*Note, error) {
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return nil, err
	}

	id := uuid.New().String()
	now := time.Now()

	noteContent := NoteContent{Title: title, Content: content}
	plaintext, err := json.Marshal(noteContent)
	if err != nil {
		return nil, err
	}

	ciphertext, err := s.crypto.Encrypt(key, plaintext)
	if err != nil {
		return nil, err
	}

	encryptedTitle, err := s.crypto.Encrypt(key, []byte(title))
	if err != nil {
		return nil, err
	}

	preview := s.extractPreview(content)
	encryptedPreview, err := s.crypto.Encrypt(key, []byte(preview))
	if err != nil {
		return nil, err
	}

	cipherPath := s.buildCipherPath("notes", id)
	fullPath := filepath.Join(s.dataDir, cipherPath)

	if err := os.MkdirAll(filepath.Dir(fullPath), 0700); err != nil {
		return nil, err
	}

	tempPath, err := fsutil.WriteTemp(fullPath, ciphertext, 0600)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tempPath)

	meta := &database.NoteMeta{
		ID:               id,
		CipherPath:       cipherPath,
		CreatedAt:        now,
		UpdatedAt:        now,
		Pinned:           false,
		EncryptedTitle:   encryptedTitle,
		EncryptedPreview: encryptedPreview,
	}

	err = s.db.ChangeFiles(map[string][]byte{cipherPath: nil}, func() error {
		if err := fsutil.Commit(tempPath, fullPath); err != nil {
			return err
		}
		return s.db.CreateNote(meta, recoveredDraft)
	})
	if err != nil {
		return nil, err
	}
	s.storeContent(meta, noteContent, key)

	return &Note{
		Revision:   noteContent.revision(),
		ID:         id,
		Title:      title,
		Content:    content,
		CreatedAt:  formatTime(now),
		UpdatedAt:  formatTime(now),
		Pinned:     false,
		NotebookID: nil,
		Tags:       []Tag{},
	}, nil
}

func (s *Service) buildCipherPath(dir, id string) string {
	prefix := id[:2]
	return filepath.Join(dir, prefix, id+".enc")
}

func (s *Service) Get(id string) (*Note, error) {
	s.db.Files.RLock()
	defer s.db.Files.RUnlock()
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return nil, err
	}

	meta, err := s.db.GetNote(id)
	if err != nil {
		return nil, err
	}

	noteContent, ok := s.cachedContent(meta)
	if !ok {
		fullPath := filepath.Join(s.dataDir, meta.CipherPath)
		ciphertext, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, err
		}
		plaintext, err := s.crypto.Decrypt(key, ciphertext)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(plaintext, &noteContent); err != nil {
			return nil, err
		}
		s.storeContent(meta, noteContent, key)
	}

	dbTags, err := s.db.GetNoteTags(id)
	if err != nil {
		return nil, err
	}

	tags := make([]Tag, len(dbTags))
	for i, t := range dbTags {
		tags[i] = Tag{ID: t.ID, Name: t.Name, Color: t.Color}
	}

	return &Note{
		Revision:   noteContent.revision(),
		ID:         meta.ID,
		Title:      noteContent.Title,
		Content:    noteContent.Content,
		CreatedAt:  formatTime(meta.CreatedAt),
		UpdatedAt:  formatTime(meta.UpdatedAt),
		Pinned:     meta.Pinned,
		DeletedAt:  formatTimePtr(meta.DeletedAt),
		NotebookID: meta.NotebookID,
		Tags:       tags,
	}, nil
}

func isUneditedEmptyInitialNote(meta *database.NoteMeta, content NoteContent) bool {
	return content.Content == "" && meta.CreatedAt.Equal(meta.UpdatedAt)
}

func (s *Service) Update(id, title, content string) (*Note, error) {
	return s.update(id, title, content, "")
}

func (s *Service) UpdateIfCurrent(id, title, content, revision string) (*Note, error) {
	if revision == "" {
		return nil, ErrEditConflict
	}
	return s.update(id, title, content, revision)
}

func (s *Service) update(id, title, content, revision string) (*Note, error) {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return nil, err
	}

	meta, err := s.db.GetNote(id)
	if err != nil {
		return nil, err
	}

	var historyRecord *database.NoteHistory
	var versions []*database.NoteHistory
	var oldContent NoteContent
	var contentChanged bool

	oldPath := filepath.Join(s.dataDir, meta.CipherPath)
	oldCiphertext, err := os.ReadFile(oldPath)
	if err != nil {
		return nil, err
	}
	{
		oldPlaintext, decErr := s.crypto.Decrypt(key, oldCiphertext)
		if decErr != nil {
			return nil, decErr
		}
		if err := json.Unmarshal(oldPlaintext, &oldContent); err != nil {
			return nil, err
		}
		contentChanged = oldContent.Title != title || oldContent.Content != content
		if revision != "" && (meta.DeletedAt != nil || (contentChanged && oldContent.revision() != revision)) {
			return nil, ErrEditConflict
		}

		if contentChanged {
			shouldCreateHistory := !isUneditedEmptyInitialNote(meta, oldContent)

			existingHistory, err := s.db.GetNoteHistory(id)
			if err != nil {
				return nil, err
			}
			if len(existingHistory) > 0 {
				lastHistory := existingHistory[0]
				if time.Since(lastHistory.CreatedAt) < historyMinInterval {
					shouldCreateHistory = false
				}
			}

			if shouldCreateHistory {
				historyID := uuid.New().String()
				historyPath := s.buildCipherPath("history", historyID)
				historyRecord = &database.NoteHistory{ID: historyID, NoteID: id, CipherPath: historyPath, CreatedAt: time.Now()}
				versions = append([]*database.NoteHistory{historyRecord}, existingHistory...)
			}
		}
	}

	noteContent := NoteContent{Title: title, Content: content}
	plaintext, err := json.Marshal(noteContent)
	if err != nil {
		return nil, err
	}

	ciphertext, err := s.crypto.Encrypt(key, plaintext)
	if err != nil {
		return nil, err
	}

	encryptedTitle, err := s.crypto.Encrypt(key, []byte(title))
	if err != nil {
		return nil, err
	}

	preview := s.extractPreview(content)
	encryptedPreview, err := s.crypto.Encrypt(key, []byte(preview))
	if err != nil {
		return nil, err
	}

	fullPath := filepath.Join(s.dataDir, meta.CipherPath)
	tempPath, err := fsutil.WriteTemp(fullPath, ciphertext, 0600)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tempPath)

	if contentChanged {
		meta.UpdatedAt = time.Now()
	}
	meta.EncryptedTitle = encryptedTitle
	meta.EncryptedPreview = encryptedPreview
	originals := map[string][]byte{meta.CipherPath: oldCiphertext}
	if historyRecord != nil {
		originals[historyRecord.CipherPath] = nil
	}
	err = s.db.ChangeFiles(originals, func() error {
		if historyRecord != nil {
			path := filepath.Join(s.dataDir, historyRecord.CipherPath)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				return err
			}
			if err := fsutil.WriteFileAtomic(path, oldCiphertext, 0600); err != nil {
				return err
			}
		}
		if err := fsutil.Commit(tempPath, fullPath); err != nil {
			return err
		}
		return s.db.UpdateNoteAndCreateHistory(meta, historyRecord, s.draftSession+":"+id)
	})
	if err != nil {
		return nil, err
	}
	if err := s.pruneHistory(versions, historyMaxBytes); err != nil {
		log.Printf("prune history: %v", err)
	}
	s.storeContent(meta, noteContent, key)

	dbTags, _ := s.db.GetNoteTags(id)
	tags := make([]Tag, len(dbTags))
	for i, t := range dbTags {
		tags[i] = Tag{ID: t.ID, Name: t.Name, Color: t.Color}
	}

	return &Note{
		Revision:   noteContent.revision(),
		ID:         meta.ID,
		Title:      title,
		Content:    content,
		CreatedAt:  formatTime(meta.CreatedAt),
		UpdatedAt:  formatTime(meta.UpdatedAt),
		Pinned:     meta.Pinned,
		DeletedAt:  formatTimePtr(meta.DeletedAt),
		NotebookID: meta.NotebookID,
		Tags:       tags,
	}, nil
}

func (s *Service) SetPinned(id string, pinned bool) error {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	return s.db.SetNotePinned(id, pinned)
}

func (s *Service) SoftDelete(id string) error {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	return s.db.SoftDeleteNote(id)
}

func (s *Service) BatchSoftDelete(ids []string) error {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	return s.db.BatchSoftDeleteNotes(ids)
}

func (s *Service) Restore(id string) error {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	return s.db.RestoreNote(id)
}

func (s *Service) Delete(id string) error {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	meta, err := s.db.GetNote(id)
	if err != nil {
		return err
	}

	history, err := s.db.GetNoteHistory(id)
	if err != nil {
		return err
	}
	paths := []string{meta.CipherPath}
	for _, item := range history {
		paths = append(paths, item.CipherPath)
	}
	originals := make(map[string][]byte)
	for _, name := range paths {
		data, err := os.ReadFile(filepath.Join(s.dataDir, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		originals[name] = data
	}
	err = s.db.ChangeFiles(originals, func() error {
		for name := range originals {
			if err := os.Remove(filepath.Join(s.dataDir, name)); err != nil {
				return err
			}
		}
		return s.db.DeleteNotePermanently(id)
	})
	if err != nil {
		return err
	}
	s.removeCachedContent(id)
	return nil
}

func (s *Service) SetNotebook(id string, notebookID *string) error {
	return s.db.SetNoteNotebook(id, notebookID)
}

func (s *Service) SetNotesNotebook(noteIDs []string, notebookID *string) error {
	return s.db.SetNotesNotebook(noteIDs, notebookID)
}

func (s *Service) ReorderNotes(ids []string) error {
	return s.db.ReorderNotes(ids)
}
