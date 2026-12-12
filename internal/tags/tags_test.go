package tags

import (
	"path/filepath"
	"testing"
	"time"

	"locknote/internal/database"
)

func newTagService(t *testing.T) *Service {
	t.Helper()
	db, err := database.New(filepath.Join(t.TempDir(), "tags.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewService(db)
}

func TestTagServiceUniqueNamesAndSortedList(t *testing.T) {
	service := newTagService(t)
	zulu, err := service.Create("Zulu", "")
	if err != nil {
		t.Fatal(err)
	}
	if zulu.ID == "" || zulu.Name != "Zulu" || zulu.Color != "#10b981" {
		t.Fatalf("unexpected default tag: %+v", zulu)
	}
	alpha, err := service.Create("Alpha", "#123456")
	if err != nil {
		t.Fatal(err)
	}
	if alpha.Color != "#123456" {
		t.Fatalf("unexpected color: %q", alpha.Color)
	}
	if _, err := service.Create("Alpha", ""); err == nil {
		t.Fatal("duplicate creation succeeded")
	}
	if _, err := service.Update(zulu.ID, "Alpha", "#ffffff"); err == nil {
		t.Fatal("duplicate rename succeeded")
	}
	tags, err := service.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || *tags[0] != *alpha || *tags[1] != *zulu {
		t.Fatalf("unexpected tags after rejected changes: %v", tags)
	}
	updated, err := service.Update(alpha.ID, "Beta", "")
	if err != nil {
		t.Fatal(err)
	}
	want := Tag{ID: alpha.ID, Name: "Beta", Color: ""}
	if *updated != want {
		t.Fatalf("updated tag = %+v, want %+v", updated, want)
	}
	tags, err = service.List()
	if err != nil || len(tags) != 2 || *tags[0] != want {
		t.Fatalf("list after update: %v, %v", tags, err)
	}
}

func TestTagServiceNoteAssociations(t *testing.T) {
	service := newTagService(t)
	now := time.Now()
	for _, id := range []string{"first", "second"} {
		note := &database.NoteMeta{ID: id, CipherPath: id + ".enc", CreatedAt: now, UpdatedAt: now}
		if err := service.db.CreateNote(note, ""); err != nil {
			t.Fatal(err)
		}
	}
	shared, err := service.Create("Shared", "")
	if err != nil {
		t.Fatal(err)
	}
	keep, err := service.Create("Keep", "")
	if err != nil {
		t.Fatal(err)
	}
	checkTags := func(noteID string, ids ...string) {
		t.Helper()
		tags, err := service.db.GetNoteTags(noteID)
		if err != nil {
			t.Fatal(err)
		}
		if len(tags) != len(ids) {
			t.Fatalf("%s has %d tags, want %d", noteID, len(tags), len(ids))
		}
		for index, id := range ids {
			if tags[index].ID != id {
				t.Fatalf("%s tag %d = %s, want %s", noteID, index, tags[index].ID, id)
			}
		}
	}
	for _, id := range []string{"first", "second", "first"} {
		if err := service.AddToNote(id, shared.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.AddToNote("first", keep.ID); err != nil {
		t.Fatal(err)
	}
	checkTags("first", keep.ID, shared.ID)
	if err := service.RemoveFromNote("first", shared.ID); err != nil {
		t.Fatal(err)
	}
	checkTags("first", keep.ID)
	checkTags("second", shared.ID)
	if err := service.AddToNote("first", shared.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(shared.ID); err != nil {
		t.Fatal(err)
	}
	checkTags("first", keep.ID)
	checkTags("second")
	if tags, err := service.List(); err != nil || len(tags) != 1 || *tags[0] != *keep {
		t.Fatalf("list after delete: %v, %v", tags, err)
	}
}
