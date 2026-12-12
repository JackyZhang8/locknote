package attachments

import (
	"bytes"
	"github.com/google/uuid"
	"locknote/internal/database"
	"os"
	"path/filepath"
	"testing"
)

func TestOrphanThumbnailCleanup(t *testing.T) {
	dir := t.TempDir()
	store, err := database.New(filepath.Join(dir, "locknote.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := NewService(store, dir)
	if _, err := service.OrphanThumbnails(true); err == nil {
		t.Fatal("locked cleanup")
	}
	service.SetMasterKey(bytes.Repeat([]byte{7}, 32))
	write := func(name string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("cache"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	orphan, trash, original := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, id := range []string{orphan, trash, original} {
		write(buildThumbnailCipherPath(id))
	}
	write(buildCipherPath(original))
	write("attachments/other.thumb.enc")
	if err := store.CreateAttachment(&database.AttachmentMeta{ID: trash, CipherPath: buildCipherPath(trash)}); err != nil {
		t.Fatal(err)
	}
	if err := store.SoftDeleteAttachment(trash); err != nil {
		t.Fatal(err)
	}
	for _, remove := range []bool{false, true} {
		if count, err := service.OrphanThumbnails(remove); err != nil || count != 1 {
			t.Fatal(count, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, buildThumbnailCipherPath(orphan))); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, path := range []string{buildThumbnailCipherPath(trash), buildThumbnailCipherPath(original), buildCipherPath(original), "attachments/other.thumb.enc"} {
		if _, err := os.Stat(filepath.Join(dir, path)); err != nil {
			t.Fatal(err)
		}
	}
}
