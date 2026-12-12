package notebooks

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"locknote/internal/database"
)

func newNotebookService(t *testing.T) *Service {
	t.Helper()
	db, err := database.New(filepath.Join(t.TempDir(), "notebooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewService(db)
}

func TestNotebookServiceLifecycle(t *testing.T) {
	service := newNotebookService(t)
	book, err := service.Create("Inbox", "")
	if err != nil {
		t.Fatal(err)
	}
	if book.ID == "" || book.Name != "Inbox" || book.Icon != "📓" || book.Pinned || book.SortOrder != 0 {
		t.Fatalf("unexpected new notebook: %+v", book)
	}
	if err := service.SetPinned(book.ID, true); err != nil {
		t.Fatal(err)
	}
	updated, err := service.Update(book.ID, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != book.ID || updated.Name != "Work" || updated.Icon != book.Icon || !updated.Pinned {
		t.Fatalf("unexpected rename: %+v", updated)
	}
	if _, err := service.Update(book.ID, "Archive", "📦"); err != nil {
		t.Fatal(err)
	}
	books, err := service.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 1 || books[0].ID != book.ID || books[0].Name != "Archive" || books[0].Icon != "📦" || !books[0].Pinned {
		t.Fatalf("unexpected stored notebooks: %v", books)
	}
	for _, stamp := range []string{books[0].CreatedAt, books[0].UpdatedAt} {
		if _, err := time.Parse(time.RFC3339Nano, stamp); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Delete(book.ID); err != nil {
		t.Fatal(err)
	}
	if books, err := service.List(); err != nil || len(books) != 0 {
		t.Fatalf("list after delete: %v, %v", books, err)
	}
	if _, err := service.Update(book.ID, "Missing", ""); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("update deleted notebook: %v", err)
	}
}

func TestNotebookServiceOrdersByPinThenPositionThenName(t *testing.T) {
	service := newNotebookService(t)
	var ids []string
	for position, name := range []string{"Zulu", "Alpha", "Beta"} {
		book, err := service.Create(name, "")
		if err != nil {
			t.Fatal(err)
		}
		if book.SortOrder != position {
			t.Fatalf("%s position = %d, want %d", name, book.SortOrder, position)
		}
		ids = append(ids, book.ID)
	}
	checkOrder := func(names ...string) {
		t.Helper()
		books, err := service.List()
		if err != nil {
			t.Fatal(err)
		}
		if len(books) != len(names) {
			t.Fatalf("got %d notebooks, want %d", len(books), len(names))
		}
		for index, name := range names {
			if books[index].Name != name {
				t.Fatalf("position %d: got %s, want %s", index, books[index].Name, name)
			}
		}
	}
	if err := service.UpdateSortOrder(ids[1], 0); err != nil {
		t.Fatal(err)
	}
	checkOrder("Alpha", "Zulu", "Beta")
	if err := service.ReorderNotebooks([]string{ids[2], ids[0], ids[1]}); err != nil {
		t.Fatal(err)
	}
	checkOrder("Beta", "Zulu", "Alpha")
	if err := service.SetPinned(ids[1], true); err != nil {
		t.Fatal(err)
	}
	checkOrder("Alpha", "Beta", "Zulu")
	if err := service.SetPinned(ids[1], false); err != nil {
		t.Fatal(err)
	}
	checkOrder("Beta", "Zulu", "Alpha")
}
