package database

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestLargeTagBatch(t *testing.T) {
	store, err := New(filepath.Join(t.TempDir(), "locknote.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.db.Exec(`INSERT INTO notes(id,cipher_path,created_at,updated_at) VALUES ('last','last.enc',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
		INSERT INTO tags(id,name) VALUES ('tag','needle'); INSERT INTO note_tags VALUES ('last','tag')`); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 40001)
	ids[len(ids)-1] = "last"
	tags, err := store.GetNoteTagsBatch(ids)
	if err != nil || len(tags["last"]) != 1 || tags["last"][0].Name != "needle" {
		t.Fatal(tags, err)
	}
}

func BenchmarkNoteScale(bench *testing.B) {
	for _, size := range []int{10_000, 100_000} {
		bench.Run(fmt.Sprint(size), func(bench *testing.B) {
			store, err := New(filepath.Join(bench.TempDir(), "locknote.db"))
			if err != nil {
				bench.Fatal(err)
			}
			defer store.Close()
			_, err = store.db.Exec(`WITH RECURSIVE seq(num) AS (
				SELECT 1 UNION ALL SELECT num+1 FROM seq WHERE num < ?
			) INSERT INTO notes(id,cipher_path,created_at,updated_at,pinned,sort_order,encrypted_title,encrypted_preview)
			SELECT printf('%036d',num), printf('notes/%036d.enc',num), CURRENT_TIMESTAMP,
			       datetime(1700000000+num,'unixepoch'), num%100=0, num%10, zeroblob(64), zeroblob(256) FROM seq`, size)
			if err != nil {
				bench.Fatal(err)
			}
			for _, offset := range []int{0, size - 50} {
				bench.Run(fmt.Sprintf("page-offset-%d", offset), func(bench *testing.B) {
					for bench.Loop() {
						rows, total, err := store.ListNotesPaginated(50, offset)
						if err != nil || total != size || len(rows) != 50 {
							bench.Fatalf("rows=%d total=%d err=%v", len(rows), total, err)
						}
					}
				})
			}
			bench.Run("visit-content", func(bench *testing.B) {
				for bench.Loop() {
					count := 0
					err := store.VisitContent(func(_, _, _, _ string) error {
						count++
						return nil
					})
					if err != nil || count != size {
						bench.Fatalf("visited=%d err=%v", count, err)
					}
				}
			})
		})
	}
}
