package notes

import (
	"context"
	"encoding/json"
	"locknote/internal/database"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// searchWorkerCount 是搜索时并发解密的 worker 数量。
var searchWorkerCount = 8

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
