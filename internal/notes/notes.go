// https://github.com/JackyZhang8/locknote
// 一个简单、可靠、离线优先的桌面加密笔记软件。
// A simple, reliable, offline-first encrypted note-taking desktop app.
package notes

import (
	"archive/zip"
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"locknote/internal/attachments"
	"locknote/internal/crypto"
	"locknote/internal/database"
	"locknote/internal/fsutil"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

type cachedNoteContent struct {
	id         string
	updatedAt  time.Time
	cipherPath string
	title      string
	content    string
	size       int
}

// 缓存上限：条目数与字节数任一超限都会淘汰最久未使用的内容。
var (
	maxContentCacheEntries = 500
	maxContentCacheBytes   = 32 << 20
	// searchWorkerCount 是搜索时并发解密的 worker 数量。
	searchWorkerCount = 8
)

var (
	maxImportZipFileSize  int64 = 500 * 1024 * 1024
	maxImportZipTotalSize int64 = 4 * 1024 * 1024 * 1024
	maxImportZipEntries         = 100000
)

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

var ErrEditConflict = errors.New("EDIT_CONFLICT")

func (content NoteContent) revision() string {
	hash := sha256.New()
	fmt.Fprintf(hash, "%d:", len(content.Title))
	io.WriteString(hash, content.Title)
	io.WriteString(hash, content.Content)
	return fmt.Sprintf("%x", hash.Sum(nil))
}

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

func (s *Service) ClearContentCache() {
	s.cacheMu.Lock()
	s.initCacheLocked()
	s.cacheMu.Unlock()
}

func (s *Service) initCacheLocked() {
	s.contentCache = make(map[string]*list.Element)
	s.cacheOrder = list.New()
	s.cacheBytes = 0
}

func (s *Service) cachedContent(meta *database.NoteMeta) (NoteContent, bool) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()

	element, ok := s.contentCache[meta.ID]
	if !ok {
		return NoteContent{}, false
	}
	cached := element.Value.(*cachedNoteContent)
	if cached.cipherPath != meta.CipherPath || !cached.updatedAt.Equal(meta.UpdatedAt) {
		s.dropCachedContentLocked(meta.ID)
		return NoteContent{}, false
	}
	s.cacheOrder.MoveToFront(element)
	return NoteContent{Title: cached.title, Content: cached.content}, true
}

func (s *Service) storeContent(meta *database.NoteMeta, content NoteContent, key []byte) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.masterKey == nil || !bytes.Equal(key, s.masterKey) {
		return
	}
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()

	if s.contentCache == nil || s.cacheOrder == nil {
		s.initCacheLocked()
	}
	s.dropCachedContentLocked(meta.ID)

	entry := &cachedNoteContent{
		id:         meta.ID,
		updatedAt:  meta.UpdatedAt,
		cipherPath: meta.CipherPath,
		title:      content.Title,
		content:    content.Content,
	}
	// 粗略估算内存占用：正文与标题的字节数，加固定的结构开销。
	entry.size = len(entry.title) + len(entry.content) + 128

	s.contentCache[meta.ID] = s.cacheOrder.PushFront(entry)
	s.cacheBytes += entry.size
	s.evictCacheLocked()
}

// evictCacheLocked 从尾部淘汰最久未使用的内容，直到满足条目与字节上限。
func (s *Service) evictCacheLocked() {
	for s.cacheOrder != nil && s.cacheOrder.Len() > 0 {
		if len(s.contentCache) <= maxContentCacheEntries && s.cacheBytes <= maxContentCacheBytes {
			return
		}
		oldest := s.cacheOrder.Back()
		if oldest == nil {
			return
		}
		s.cacheOrder.Remove(oldest)
		entry := oldest.Value.(*cachedNoteContent)
		delete(s.contentCache, entry.id)
		s.cacheBytes -= entry.size
	}
}

func (s *Service) dropCachedContentLocked(id string) {
	if s.contentCache == nil {
		return
	}
	element, ok := s.contentCache[id]
	if !ok {
		return
	}
	s.cacheOrder.Remove(element)
	s.cacheBytes -= element.Value.(*cachedNoteContent).size
	delete(s.contentCache, id)
}

func (s *Service) removeCachedContent(id string) {
	s.cacheMu.Lock()
	s.dropCachedContentLocked(id)
	s.cacheMu.Unlock()
}

func (s *Service) getMasterKey() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.masterKey == nil {
		return nil, errors.New("not unlocked")
	}
	return append([]byte(nil), s.masterKey...), nil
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

func (s *Service) Search(query string) ([]*Note, error) {
	return s.search(context.Background(), query)
}

func (s *Service) beginSearch(id string) (context.Context, context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopSearch != nil {
		s.stopSearch()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.searchID, s.stopSearch = id, cancel
	return ctx, cancel
}

func (s *Service) CancelSearch(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == s.searchID && s.stopSearch != nil {
		s.stopSearch()
		s.stopSearch = nil
	}
}

type SearchProgress func(done, total int, batch []*Note)

func (s *Service) SearchRequest(query, id string, progress SearchProgress) ([]*Note, error) {
	ctx, cancel := s.beginSearch(id)
	defer cancel()
	return s.searchBatches(ctx, query, 128, progress)
}

func (s *Service) search(ctx context.Context, query string) ([]*Note, error) {
	return s.searchBatches(ctx, query, 128, nil)
}

func (s *Service) searchBatches(ctx context.Context, query string, size int, progress SearchProgress) ([]*Note, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.db.Files.RLock()
	defer s.db.Files.RUnlock()
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return nil, err
	}

	metas, err := s.db.SearchMetadata(ctx)
	if err != nil {
		return nil, err
	}

	query = strings.ToLower(query)
	results := make([]*Note, 0)
	done := 0
	for chunk := range slices.Chunk(metas, size) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		batch, err := s.searchChunk(ctx, chunk, key, query)
		if err != nil {
			return nil, err
		}
		results = append(results, batch...)
		done += len(chunk)
		if progress != nil && ctx.Err() == nil {
			progress(done, len(metas), batch)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func (s *Service) searchChunk(ctx context.Context, metas []*database.NoteMeta, key []byte, query string) ([]*Note, error) {
	noteIDs := make([]string, len(metas))
	for i, meta := range metas {
		noteIDs[i] = meta.ID
	}
	tagsByNoteID, err := s.db.GetNoteTagsBatchContext(ctx, noteIDs)
	if err != nil {
		return nil, err
	}

	// 搜索需要解密全部笔记，串行在笔记较多时会有明显延迟。
	// 这里用固定数量的 worker 并发解密，结果按 DB 顺序回填以保持排序稳定。
	matched := make([]*Note, len(metas))
	workers := searchWorkerCount
	if workers > len(metas) {
		workers = len(metas)
	}
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					return
				}
				meta := metas[index]
				if note, ok := s.matchNote(meta, key, query, tagsByNoteID[meta.ID]); ok {
					matched[index] = note
				}
			}
		}()
	}
dispatch:
	for index := range metas {
		select {
		case jobs <- index:
		case <-ctx.Done():
			break dispatch
		}
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	results := make([]*Note, 0, len(matched))
	for _, note := range matched {
		if note != nil {
			results = append(results, note)
		}
	}

	return results, nil
}

// matchNote 判断单篇笔记是否命中查询，命中时返回列表项。
func (s *Service) matchNote(meta *database.NoteMeta, key []byte, query string, dbTags []*database.Tag) (*Note, bool) {
	noteContent, ok := s.cachedContent(meta)
	if !ok {
		fullPath := filepath.Join(s.dataDir, meta.CipherPath)
		ciphertext, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, false
		}
		plaintext, err := s.crypto.Decrypt(key, ciphertext)
		if err != nil {
			return nil, false
		}
		if err := json.Unmarshal(plaintext, &noteContent); err != nil {
			return nil, false
		}
		s.storeContent(meta, noteContent, key)
	}

	tags := make([]Tag, len(dbTags))
	tagMatch := false
	for i, t := range dbTags {
		tags[i] = Tag{ID: t.ID, Name: t.Name, Color: t.Color}
		if strings.Contains(strings.ToLower(t.Name), query) {
			tagMatch = true
		}
	}

	titleMatch := strings.Contains(strings.ToLower(noteContent.Title), query)
	contentMatch := strings.Contains(strings.ToLower(noteContent.Content), query)
	if !titleMatch && !contentMatch && !tagMatch {
		return nil, false
	}

	return &Note{
		ID:         meta.ID,
		Title:      noteContent.Title,
		Content:    s.extractPreview(noteContent.Content),
		CreatedAt:  formatTime(meta.CreatedAt),
		UpdatedAt:  formatTime(meta.UpdatedAt),
		Pinned:     meta.Pinned,
		DeletedAt:  formatTimePtr(meta.DeletedAt),
		NotebookID: meta.NotebookID,
		Tags:       tags,
	}, true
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

func (s *Service) SetNotebook(id string, notebookID *string) error {
	return s.db.SetNoteNotebook(id, notebookID)
}

func (s *Service) SetNotesNotebook(noteIDs []string, notebookID *string) error {
	return s.db.SetNotesNotebook(noteIDs, notebookID)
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

func (s *Service) ReorderNotes(ids []string) error {
	return s.db.ReorderNotes(ids)
}

func (s *Service) ImportFromBackup(backupPath, displayKey string) (int, error) {
	key, err := s.getMasterKey()
	clear(key)
	if err != nil {
		return 0, err
	}

	candidates := s.crypto.DataKeyCandidates(displayKey)
	if len(candidates) == 0 {
		return 0, errors.New("无效的密钥格式")
	}

	tempDir, err := os.MkdirTemp("", "locknote-import-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(tempDir)

	if err := s.extractZip(backupPath, tempDir); err != nil {
		return 0, err
	}

	notesDir := filepath.Join(tempDir, "notes")
	if _, err := os.Stat(notesDir); err != nil {
		return 0, errors.New("备份文件格式无效：找不到笔记目录")
	}

	// 备份不包含校验文件，无法判断它是哪个版本的密钥派生的，
	// 因此依次尝试当前版本与历史版本，取第一个能导入的。
	var lastErr error
	for _, importKey := range candidates {
		importedCount, matched, importErr := s.importNotesWithKey(notesDir, importKey)
		if matched {
			s.ClearContentCache()
			return importedCount, importErr
		}
		lastErr = importErr
	}

	return 0, errors.Join(errors.New("无法导入任何笔记，请检查密钥是否正确"), lastErr)
}

func (s *Service) importNotesWithKey(notesDir string, importKey []byte) (int, bool, error) {
	images := attachments.NewService(s.db, s.dataDir)
	s.mu.RLock()
	images.SetMasterKey(s.masterKey)
	s.mu.RUnlock()
	defer images.SetMasterKey(nil)
	mapped := make(map[string]string)
	importedCount, failed := 0, 0
	matched := false
	var reasons []string
	failure := func(path string, err error) error {
		failed++
		if len(reasons) < 5 {
			reasons = append(reasons, filepath.Base(path)+": "+err.Error())
		}
		return nil
	}
	err := filepath.Walk(notesDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return failure(path, walkErr)
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".enc") {
			return nil
		}

		ciphertext, err := os.ReadFile(path)
		if err != nil {
			return failure(path, err)
		}

		plaintext, err := s.crypto.Decrypt(importKey, ciphertext)
		if err != nil {
			return failure(path, fmt.Errorf("解密失败: %w", err))
		}
		matched = true

		var noteContent NoteContent
		if err := json.Unmarshal(plaintext, &noteContent); err != nil {
			return failure(path, err)
		}

		if err := s.importNote(noteContent, filepath.Dir(notesDir), importKey, images, mapped); err != nil {
			return failure(path, err)
		}
		importedCount++
		return nil
	})
	if failed > 0 {
		err = fmt.Errorf("共 %d 项，已导入 %d 篇，失败 %d 项：%s", importedCount+failed, importedCount, failed, strings.Join(reasons, "; "))
	}
	return importedCount, matched, err
}

func (s *Service) extractZip(zipPath, destDir string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()

	if len(reader.File) > maxImportZipEntries {
		return fmt.Errorf("zip contains too many entries (%d)", len(reader.File))
	}
	root := filepath.Clean(destDir)
	var totalSize int64
	for _, file := range reader.File {
		if filepath.IsAbs(file.Name) {
			continue
		}
		cleanDestPath := filepath.Clean(filepath.Join(root, filepath.FromSlash(file.Name)))
		relative, err := filepath.Rel(root, cleanDestPath)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
			continue
		}

		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(cleanDestPath, 0700); err != nil {
				return err
			}
			continue
		}

		if maxImportZipFileSize < 0 || file.UncompressedSize64 > uint64(maxImportZipFileSize) {
			return errors.New("file in zip exceeds size limit")
		}
		remaining := maxImportZipTotalSize - totalSize
		limit := maxImportZipFileSize + 1
		if remaining < limit {
			limit = remaining + 1
		}
		if limit < 0 {
			limit = 0
		}

		if err := os.MkdirAll(filepath.Dir(cleanDestPath), 0700); err != nil {
			return err
		}

		destFile, err := os.OpenFile(cleanDestPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {
			return err
		}

		srcFile, err := file.Open()
		if err != nil {
			destFile.Close()
			return err
		}

		copied, copyErr := io.Copy(destFile, io.LimitReader(srcFile, limit))
		sourceCloseErr := srcFile.Close()
		destCloseErr := destFile.Close()
		if copyErr != nil {
			return copyErr
		}
		if sourceCloseErr != nil {
			return sourceCloseErr
		}
		if destCloseErr != nil {
			return destCloseErr
		}
		if copied > maxImportZipFileSize {
			return errors.New("file in zip exceeds size limit")
		}
		totalSize += copied
		if totalSize > maxImportZipTotalSize {
			return errors.New("zip exceeds total size limit")
		}
	}

	return nil
}

func (s *Service) MigrateOldNotes() (int, error) {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return 0, err
	}

	metas, err := s.db.ListNotes(true)
	if err != nil {
		return 0, err
	}

	migratedCount := 0
	for _, meta := range metas {
		needsUpdate := false
		oldPath := filepath.Join(s.dataDir, meta.CipherPath)

		// Check if file needs to be moved to new directory structure
		newCipherPath := s.buildCipherPath("notes", meta.ID)
		if meta.CipherPath != newCipherPath {
			newFullPath := filepath.Join(s.dataDir, newCipherPath)

			// Only migrate if old file exists and new path is different
			if _, err := os.Stat(oldPath); err == nil {
				if err := os.MkdirAll(filepath.Dir(newFullPath), 0700); err != nil {
					continue
				}

				// Copy file to new location
				ciphertext, err := os.ReadFile(oldPath)
				if err != nil {
					continue
				}

				if err := fsutil.WriteFileAtomic(newFullPath, ciphertext, 0600); err != nil {
					continue
				}

				// Remove old file after successful copy
				os.Remove(oldPath)

				meta.CipherPath = newCipherPath
				needsUpdate = true
			}
		}

		// Check if encrypted_title/preview needs to be populated
		if meta.EncryptedTitle == nil {
			fullPath := filepath.Join(s.dataDir, meta.CipherPath)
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

			encryptedTitle, err := s.crypto.Encrypt(key, []byte(noteContent.Title))
			if err != nil {
				continue
			}

			preview := s.extractPreview(noteContent.Content)
			encryptedPreview, err := s.crypto.Encrypt(key, []byte(preview))
			if err != nil {
				continue
			}

			meta.EncryptedTitle = encryptedTitle
			meta.EncryptedPreview = encryptedPreview
			needsUpdate = true
		}

		if needsUpdate {
			if err := s.db.UpdateNote(meta); err != nil {
				continue
			}
			migratedCount++
		}
	}

	return migratedCount, nil
}
