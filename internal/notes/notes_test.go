package notes

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"locknote/internal/apperror"
	"locknote/internal/backup"
	"locknote/internal/database"
)

func TestLargeUnicodePreviewBoundary(t *testing.T) {
	service := &Service{}
	want := strings.Repeat("文", previewMaxRunes-1) + "😀"
	if got := service.extractPreview(want + strings.Repeat("more", 250000)); got != want {
		t.Fatal(got)
	}
}

func TestSearchBatches(t *testing.T) {
	service := newTestNotesService(t)
	for range 5 {
		if _, err := service.Create("match", "body"); err != nil {
			t.Fatal(err)
		}
	}
	var streamed []*Note
	var steps []int
	results, err := service.searchBatches(context.Background(), "match", 2, func(done, total int, batch []*Note) {
		if total != 5 {
			t.Fatal(total)
		}
		steps = append(steps, done)
		streamed = append(streamed, batch...)
	})
	if err != nil || fmt.Sprint(steps) != "[2 4 5]" || len(results) != 5 || len(streamed) != 5 {
		t.Fatal(steps, err)
	}
	for index, note := range results {
		if note.ID != streamed[index].ID {
			t.Fatal("batch order")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	_, err = service.searchBatches(ctx, "absent", 2, func(done, total int, batch []*Note) { calls++; cancel() })
	if err != context.Canceled || calls != 1 {
		t.Fatal(calls, err)
	}
}

func TestSearchRequestCancellation(t *testing.T) {
	service := newTestNotesService(t)
	first, finish := service.beginSearch("first")
	second, done := service.beginSearch("second")
	defer done()
	finish()
	service.CancelSearch("first")
	if first.Err() != context.Canceled || second.Err() != nil {
		t.Fatal("stale request affected newer search")
	}
	service.CancelSearch("second")
	if _, err := service.search(second, "word"); err != context.Canceled {
		t.Fatal(err)
	}
	third, end := service.beginSearch("third")
	defer end()
	service.SetMasterKey(nil)
	if third.Err() != context.Canceled {
		t.Fatal("lock did not cancel search")
	}
}

func TestHealthReusesOnlyVerifiedImages(t *testing.T) {
	service := newTestNotesService(t)
	raw, err := service.crypto.Encrypt(service.masterKey, []byte("image"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(service.dataDir, "pic.enc")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.db.CreateAttachment(&database.AttachmentMeta{ID: "pic", CipherPath: "pic.enc", CreatedAt: time.Now(), UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	for expected := range 2 {
		report, err := service.CheckHealth()
		if err != nil || report.reusedImages != expected || report.Damaged != 0 {
			t.Fatal(report, err)
		}
	}
	service.SetMasterKey(nil)
	if len(service.verifiedImages) != 0 {
		t.Fatal("lock retained image checks")
	}
	service.SetMasterKey(bytes.Repeat([]byte{6}, 32))
	if _, err := service.CheckHealth(); err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if report, err := service.CheckHealth(); err != nil || report.Damaged != 1 || report.reusedImages != 0 {
		t.Fatal(report, err)
	}
}

func TestHealthReadsActualFiles(t *testing.T) {
	service := newTestNotesService(t)
	for _, name := range []string{"missing", "bad", "ok"} {
		note, err := service.Create(name, "![sample](locknote-attachment://12345678-1234-1234-1234-123456789abc)")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(service.dataDir, service.buildCipherPath("notes", note.ID))
		switch name {
		case "missing":
			err = os.Remove(path)
		case "bad":
			err = os.WriteFile(path, []byte("bad"), 0600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	report, err := service.CheckHealth()
	if err != nil || report.Notes != 3 || report.Missing != 1 || report.Damaged != 1 || report.BrokenLinks != 1 || !report.DatabaseOK {
		t.Fatalf("%+v %v", report, err)
	}
	service.SetMasterKey(nil)
	if _, err := service.CheckHealth(); !errors.Is(err, apperror.ErrNotUnlocked) {
		t.Fatal("locked check", err)
	}
}

func TestConcurrentSearchSaveAndLock(t *testing.T) {
	service := newTestNotesService(t)
	note, err := service.Create("saved", "content")
	if err != nil {
		t.Fatal(err)
	}
	key := bytes.Repeat([]byte{6}, 32)
	var workers sync.WaitGroup
	start := make(chan struct{})
	for _, operation := range []func() error{
		func() error { _, err := service.Search("content"); return err },
		func() error { _, err := service.Update(note.ID, "saved", "content"); return err },
		func() error { service.SetMasterKey(nil); service.SetMasterKey(key); return nil },
	} {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			for attempt := 0; attempt < 20; attempt++ {
				if err := operation(); err != nil && !errors.Is(err, apperror.ErrNotUnlocked) {
					t.Error(err)
					return
				}
			}
		}()
	}
	close(start)
	workers.Wait()
	service.SetMasterKey(nil)
	if len(service.contentCache) != 0 {
		t.Fatal("locked cache contains plaintext")
	}
	service.SetMasterKey(key)
	if saved, err := service.Get(note.ID); err != nil || saved.Content != "content" {
		t.Fatal("unreadable saved note", err)
	}
}

func TestConditionalSavePreservesNewerContent(t *testing.T) {
	service := newTestNotesService(t)
	note, err := service.Create("title", "original")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.db.SetNotePinned(note.ID, true); err != nil {
		t.Fatal(err)
	}
	latest, err := service.UpdateIfCurrent(note.ID, "title", "latest", note.Revision)
	if err != nil || !latest.Pinned {
		t.Fatal(latest, err)
	}
	if err := service.SaveDraft(note.ID, "title", "local"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateIfCurrent(note.ID, "title", "local", note.Revision); err != ErrEditConflict {
		t.Fatal(err)
	}
	if current, err := service.Get(note.ID); err != nil || current.Content != "latest" || current.Revision != latest.Revision {
		t.Fatal(current, err)
	}
	if err := service.SaveConflictCopy(note.ID, "title", "local"); err != nil {
		t.Fatal(err)
	}
	if drafts, err := service.ListDrafts(); err != nil || len(drafts) != 0 {
		t.Fatal(drafts, err)
	}
	if matches, err := service.Search("local"); err != nil || len(matches) != 1 || matches[0].ID == note.ID {
		t.Fatal(matches, err)
	}
}

func TestRecoverDraftWithDamagedSibling(t *testing.T) {
	service := newTestNotesService(t)
	note, err := service.Create("original", "saved")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.db.SaveDraft("broken", note.ID, []byte("invalid")); err != nil {
		t.Fatal(err)
	}
	if err := service.SaveDraft(note.ID, "title", "survived"); err != nil {
		t.Fatal(err)
	}
	ids, err := service.DraftIDs()
	if err != nil || len(ids) != 2 {
		t.Fatal(ids, err)
	}
	if err := service.RecoverDraft(ids[0]); err == nil {
		t.Fatal("accepted damaged draft")
	}
	if err := service.RecoverDraft(ids[1]); err != nil {
		t.Fatal(err)
	}
	if remaining, err := service.DraftIDs(); err != nil || len(remaining) != 1 || remaining[0] != "broken" {
		t.Fatal(remaining, err)
	}
	if _, err := service.ListDrafts(); err == nil {
		t.Fatal("reference checks must fail closed")
	}
	service.SetMasterKey(nil)
	if _, err := service.DraftIDs(); err == nil {
		t.Fatal("listed while locked")
	}
}

func TestEncryptedDraftRecovery(t *testing.T) {
	service := newTestNotesService(t)
	note, err := service.Create("saved", "original")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SaveDraft(note.ID, "changed", "unsaved draft text"); err != nil {
		t.Fatal(err)
	}
	stored, err := service.db.Drafts()
	if err != nil || len(stored) != 1 {
		t.Fatal(err)
	}
	if bytes.Contains(stored[0].Body, []byte("unsaved draft text")) {
		t.Fatal("draft stored in plaintext")
	}
	reopened := NewService(service.db, service.dataDir)
	if _, err := reopened.ListDrafts(); err == nil {
		t.Fatal("read drafts while locked")
	}
	reopened.SetMasterKey(bytes.Repeat([]byte{6}, 32))
	drafts, err := reopened.ListDrafts()
	if err != nil || len(drafts) != 1 || drafts[0].Content != "unsaved draft text" {
		t.Fatalf("drafts: %+v %v", drafts, err)
	}
	if err := reopened.RecoverDraft(drafts[0].ID); err != nil {
		t.Fatal(err)
	}
	if old, err := reopened.Get(note.ID); err != nil || old.Content != "original" {
		t.Fatal("overwrote original")
	}
	if list, err := reopened.List(); err != nil || len(list) != 2 {
		t.Fatal("missing recovery copy", err)
	}
	if err := reopened.SaveDraft(note.ID, "next", "next"); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Update(note.ID, "next", "next"); err != nil {
		t.Fatal(err)
	}
	if remaining, err := reopened.ListDrafts(); err != nil || len(remaining) != 0 {
		t.Fatal("stale draft", err)
	}
}

func TestUpdatePreservesUnreadableOriginal(t *testing.T) {
	service := newTestNotesService(t)
	note, err := service.Create("original", "content")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(service.dataDir, service.buildCipherPath("notes", note.ID))
	if err := os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Update(note.ID, "new", "new"); err == nil {
		t.Fatal("overwrote unreadable original")
	}
}

func TestKeyOwnership(t *testing.T) {
	service := newTestNotesService(t)
	original := bytes.Repeat([]byte{7}, 32)
	service.SetMasterKey(original)
	key, err := service.getMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	service.SetMasterKey(nil)
	if key[0] != 7 || original[0] != 7 {
		t.Fatal("lock mutated caller or active key")
	}
}

func TestImportArchiveLimitPreservesCause(t *testing.T) {
	service := newTestNotesService(t)
	if _, err := service.Create("title", "body"); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "notes.zip")
	if err := backup.NewService(service.dataDir).CreateBackup(archive); err != nil {
		t.Fatal(err)
	}
	previous := maxImportZipEntries
	t.Cleanup(func() { maxImportZipEntries = previous })
	maxImportZipEntries = 0
	err := service.extractZip(archive, t.TempDir())
	if apperror.CodeOf(err) != apperror.CodeBackupLimit || !strings.Contains(err.Error(), "too many entries") {
		t.Fatalf("expected coded entry limit, got %v", err)
	}
}

func TestPartialImportReportsCorruptNote(t *testing.T) {
	source := newTestNotesService(t)
	const display = "ABCDEFGHJKMNPQRS"
	source.SetMasterKey(source.crypto.DeriveDataKeyV2(display))
	if _, err := source.Create("valid", "body"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source.dataDir, "notes", "broken.enc"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "test.zip")
	if err := backup.NewService(source.dataDir).CreateBackup(archive); err != nil {
		t.Fatal(err)
	}
	count, err := newTestNotesService(t).ImportFromBackup(archive, display)
	if count != 1 || err == nil || !strings.Contains(err.Error(), "broken.enc") {
		t.Fatalf("imported %d: %v", count, err)
	}
}

func newTestNotesService(t *testing.T) *Service {
	t.Helper()

	dataDir := t.TempDir()
	db, err := database.New(filepath.Join(dataDir, "locknote.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Fatalf("close database: %v", err)
		}
	})

	service := NewService(db, dataDir)
	service.SetMasterKey(bytes.Repeat([]byte{6}, 32))
	return service
}

func TestListUsesEncryptedEmptyTitleWithoutReadingNoteFile(t *testing.T) {
	service := newTestNotesService(t)
	note, err := service.Create("", "body")
	if err != nil {
		t.Fatalf("create note: %v", err)
	}
	if err := os.Remove(filepath.Join(service.dataDir, service.buildCipherPath("notes", note.ID))); err != nil {
		t.Fatalf("remove note file: %v", err)
	}
	listed, err := service.List()
	if err != nil {
		t.Fatalf("list notes: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != note.ID || listed[0].Title != "" {
		t.Fatalf("listed notes = %#v, want the empty-title note", listed)
	}
}

func TestSearchUsesAndClearsContentCache(t *testing.T) {
	service := newTestNotesService(t)
	note, err := service.Create("cached title", "initial content")
	if err != nil {
		t.Fatalf("create note: %v", err)
	}
	if _, err := service.Update(note.ID, "cached title", "updated searchable content"); err != nil {
		t.Fatalf("update note: %v", err)
	}
	if err := os.Remove(filepath.Join(service.dataDir, service.buildCipherPath("notes", note.ID))); err != nil {
		t.Fatalf("remove note file: %v", err)
	}
	results, err := service.Search("searchable")
	if err != nil {
		t.Fatalf("search cached content: %v", err)
	}
	if len(results) != 1 || results[0].ID != note.ID {
		t.Fatalf("search results = %#v, want cached note", results)
	}
	service.SetMasterKey(nil)
	service.cacheMu.Lock()
	cacheSize := len(service.contentCache)
	service.cacheMu.Unlock()
	if cacheSize != 0 {
		t.Fatalf("cache size after clearing master key = %d, want 0", cacheSize)
	}
	if _, err := service.Search("searchable"); err == nil {
		t.Fatal("expected search to fail after clearing the master key")
	}
}

func TestHistoryCapacityKeepsNewest(t *testing.T) {
	service := newTestNotesService(t)
	note, err := service.Create("title", "body")
	if err != nil {
		t.Fatal(err)
	}
	var records []*database.NoteHistory
	for index := range 3 {
		id := fmt.Sprintf("ab%d", index)
		path := service.buildCipherPath("history", id)
		full := filepath.Join(service.dataDir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("1234"), 0600); err != nil {
			t.Fatal(err)
		}
		item := &database.NoteHistory{ID: id, NoteID: note.ID, CipherPath: path, CreatedAt: time.Now().Add(-time.Duration(index) * time.Hour)}
		if err := service.db.CreateNoteHistory(item); err != nil {
			t.Fatal(err)
		}
		records = append(records, item)
	}
	if err := service.pruneHistory(records, 8); err != nil {
		t.Fatal(err)
	}
	remaining, err := service.db.GetNoteHistory(note.ID)
	if err != nil || len(remaining) != 2 || remaining[1].ID != records[1].ID {
		t.Fatal(remaining, err)
	}
	if _, err := os.Stat(filepath.Join(service.dataDir, records[2].CipherPath)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := service.pruneHistory(remaining, 1); err != nil {
		t.Fatal(err)
	}
	if kept, err := service.db.GetNoteHistory(note.ID); err != nil || len(kept) != 1 || kept[0].ID != records[0].ID {
		t.Fatal(kept, err)
	}
}

func TestUpdateSkipsHistoryForUneditedEmptyInitialNote(t *testing.T) {
	service := newTestNotesService(t)

	note, err := service.Create("新建笔记", "")
	if err != nil {
		t.Fatalf("create note: %v", err)
	}

	if _, err := service.Update(note.ID, "Project plan", "Draft body"); err != nil {
		t.Fatalf("first update note: %v", err)
	}

	history, err := service.GetHistory(note.ID)
	if err != nil {
		t.Fatalf("get history after first edit: %v", err)
	}
	if len(history) != 0 {
		t.Fatalf("history count after first edit = %d, want 0", len(history))
	}
}

func TestInitialHistorySkipOnlyAppliesToEmptyContent(t *testing.T) {
	now := time.Now()
	meta := &database.NoteMeta{CreatedAt: now, UpdatedAt: now}

	if !isUneditedEmptyInitialNote(meta, NoteContent{Title: "New Note", Content: ""}) {
		t.Fatal("empty initial note should be skipped")
	}
	if isUneditedEmptyInitialNote(meta, NoteContent{Title: "New Note", Content: "body"}) {
		t.Fatal("initial note with content should not be skipped")
	}
	if isUneditedEmptyInitialNote(&database.NoteMeta{CreatedAt: now, UpdatedAt: now.Add(time.Second)}, NoteContent{Title: "New Note", Content: ""}) {
		t.Fatal("edited empty note should not be skipped")
	}
}

func TestListWithStatusCountsUndecryptableNotes(t *testing.T) {
	service := newTestNotesService(t)
	if _, err := service.Create("secret", "body"); err != nil {
		t.Fatalf("create note: %v", err)
	}

	// 换一个不匹配的密钥，模拟密文损坏或密钥不一致。
	service.SetMasterKey(bytes.Repeat([]byte{9}, 32))

	result, err := service.ListWithStatus()
	if err != nil {
		t.Fatalf("list notes with status: %v", err)
	}
	if len(result.Notes) != 0 {
		t.Fatalf("visible notes = %d, want 0", len(result.Notes))
	}
	if result.Undecryptable != 1 {
		t.Fatalf("undecryptable = %d, want 1", result.Undecryptable)
	}
	if result.Total != 1 {
		t.Fatalf("total = %d, want 1", result.Total)
	}
}

func TestListKeepsBackwardCompatibleSignature(t *testing.T) {
	service := newTestNotesService(t)
	if _, err := service.Create("secret", "body"); err != nil {
		t.Fatalf("create note: %v", err)
	}
	service.SetMasterKey(bytes.Repeat([]byte{9}, 32))

	listed, err := service.List()
	if err != nil {
		t.Fatalf("list notes: %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("listed notes = %d, want 0", len(listed))
	}
}

func newCacheTestMeta(id string) *database.NoteMeta {
	return &database.NoteMeta{ID: id, CipherPath: "notes/aa/" + id + ".enc", UpdatedAt: time.Unix(0, 0)}
}

func TestContentCacheEvictsLeastRecentlyUsed(t *testing.T) {
	service := newTestNotesService(t)
	oldEntries, oldBytes := maxContentCacheEntries, maxContentCacheBytes
	maxContentCacheEntries, maxContentCacheBytes = 2, 1<<30
	defer func() { maxContentCacheEntries, maxContentCacheBytes = oldEntries, oldBytes }()

	service.storeContent(newCacheTestMeta("a"), NoteContent{Title: "a", Content: "a"}, service.masterKey)
	service.storeContent(newCacheTestMeta("b"), NoteContent{Title: "b", Content: "b"}, service.masterKey)
	// 访问 a，使其成为最近使用；此时 b 才是最久未使用。
	if _, ok := service.cachedContent(newCacheTestMeta("a")); !ok {
		t.Fatal("a should be cached")
	}
	service.storeContent(newCacheTestMeta("c"), NoteContent{Title: "c", Content: "c"}, service.masterKey)

	service.cacheMu.Lock()
	_, hasA := service.contentCache["a"]
	_, hasB := service.contentCache["b"]
	_, hasC := service.contentCache["c"]
	size := len(service.contentCache)
	service.cacheMu.Unlock()

	if !hasA || !hasC {
		t.Fatalf("a and c should stay cached, got a=%v c=%v", hasA, hasC)
	}
	if hasB {
		t.Fatal("b should be evicted as least recently used")
	}
	if size != 2 {
		t.Fatalf("cache size = %d, want 2", size)
	}
}

func TestContentCacheEvictsByByteLimit(t *testing.T) {
	service := newTestNotesService(t)
	oldEntries, oldBytes := maxContentCacheEntries, maxContentCacheBytes
	maxContentCacheEntries, maxContentCacheBytes = 100, 700
	defer func() { maxContentCacheEntries, maxContentCacheBytes = oldEntries, oldBytes }()

	body := strings.Repeat("x", 200)
	for _, id := range []string{"one", "two", "three"} {
		service.storeContent(newCacheTestMeta(id), NoteContent{Title: "t", Content: body}, service.masterKey)
	}

	service.cacheMu.Lock()
	size := len(service.contentCache)
	bytesUsed := service.cacheBytes
	service.cacheMu.Unlock()

	if bytesUsed > maxContentCacheBytes {
		t.Fatalf("cache bytes = %d, want <= %d", bytesUsed, maxContentCacheBytes)
	}
	if size != 2 {
		t.Fatalf("cache size = %d, want 2 after byte-limit eviction", size)
	}
}

func TestSearchKeepsDatabaseOrderWithConcurrentWorkers(t *testing.T) {
	service := newTestNotesService(t)

	for i := 0; i < 12; i++ {
		title := fmt.Sprintf("note-%02d", i)
		note, err := service.Create(title, "shared keyword body")
		if err != nil {
			t.Fatalf("create note %d: %v", i, err)
		}
		// 通过更新时间拉开排序差异，让 DB 返回顺序可预期。
		if _, err := service.Update(note.ID, title, "shared keyword body"); err != nil {
			t.Fatalf("update note %d: %v", i, err)
		}
	}

	listed, err := service.List()
	if err != nil {
		t.Fatalf("list notes: %v", err)
	}
	order := make([]string, len(listed))
	for i, note := range listed {
		order[i] = note.ID
	}

	results, err := service.Search("shared keyword")
	if err != nil {
		t.Fatalf("search notes: %v", err)
	}
	if len(results) != len(order) {
		t.Fatalf("search results = %d, want %d", len(results), len(order))
	}
	for i := range results {
		if results[i].ID != order[i] {
			t.Fatalf("result %d = %s, want %s (order must follow the DB list)", i, results[i].ID, order[i])
		}
	}
}
