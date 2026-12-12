package notes

import (
	"bytes"
	"container/list"
	"locknote/internal/database"
	"time"
)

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
)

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
