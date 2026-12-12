package smartviews

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"locknote/internal/database"
)

func TestSmartViewServicePersistsAndReplacesFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "views.db")
	db, err := database.New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if db != nil {
			db.Close()
		}
	}()
	service := NewService(db)
	notebook, query, days := "work", `会议 "notes"`, 0
	filter := Filter{
		Conditions: []FilterCondition{{Field: "title", Operator: "contains", Value: "会议"}},
		TagIDs:     []string{"urgent", "team"}, NotebookID: &notebook, DaysRecent: &days, SearchQuery: &query,
	}
	view, err := service.Create("Zulu", "", filter)
	if err != nil {
		t.Fatal(err)
	}
	if view.ID == "" || view.Name != "Zulu" || view.Icon != "🔍" || view.SortOrder != 0 || !reflect.DeepEqual(view.Filter, filter) {
		t.Fatalf("unexpected view: %+v", view)
	}
	other, err := service.Create("Alpha", "⭐", Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if other.SortOrder != 1 || other.Icon != "⭐" {
		t.Fatalf("unexpected second view: %+v", other)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.New(path)
	if err != nil {
		t.Fatal(err)
	}
	service = NewService(db)
	views, err := service.List()
	if err != nil || !reflect.DeepEqual(views, []*SmartView{view, other}) {
		t.Fatalf("list after reopening: %v, %v", views, err)
	}
	stored, err := service.Get(view.ID)
	if err != nil || !reflect.DeepEqual(stored, view) {
		t.Fatalf("get after reopening: %+v, %v", stored, err)
	}
	replacement := Filter{TagIDs: []string{"later"}}
	want := &SmartView{ID: view.ID, Name: "Later", Icon: "🔍", Filter: replacement, SortOrder: 0}
	updated, err := service.Update(view.ID, want.Name, "", replacement)
	if err != nil || !reflect.DeepEqual(updated, want) {
		t.Fatalf("update: %+v, %v", updated, err)
	}
	stored, err = service.Get(view.ID)
	if err != nil || !reflect.DeepEqual(stored, want) {
		t.Fatalf("get after replacement: %+v, %v", stored, err)
	}
	if err := service.Delete(view.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(view.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("get deleted view: %v", err)
	}
	if _, err := service.Update(view.ID, "Missing", "", Filter{}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("update deleted view: %v", err)
	}
	views, err = service.List()
	if err != nil || !reflect.DeepEqual(views, []*SmartView{other}) {
		t.Fatalf("list after delete: %v, %v", views, err)
	}
}

func TestSmartViewServiceSkipsMalformedFilterOnlyWhenListing(t *testing.T) {
	db, err := database.New(filepath.Join(t.TempDir(), "views.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	broken := &database.SmartView{ID: "broken", Name: "Broken", FilterJSON: "{", SortOrder: 7}
	if err := db.CreateSmartView(broken); err != nil {
		t.Fatal(err)
	}
	service := NewService(db)
	valid, err := service.Create("Valid", "", Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if valid.SortOrder != 8 {
		t.Fatalf("next sort order = %d, want 8", valid.SortOrder)
	}
	var syntaxError *json.SyntaxError
	if _, err := service.Get(broken.ID); !errors.As(err, &syntaxError) {
		t.Fatalf("expected JSON syntax error, got %v", err)
	}
	views, err := service.List()
	if err != nil || !reflect.DeepEqual(views, []*SmartView{valid}) {
		t.Fatalf("list with invalid filter: %v, %v", views, err)
	}
	repaired, err := service.Update(broken.ID, "Fixed", "✅", Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if repaired.Icon != "✅" || repaired.SortOrder != 7 {
		t.Fatalf("unexpected repaired view: %+v", repaired)
	}
	views, err = service.List()
	if err != nil || !reflect.DeepEqual(views, []*SmartView{repaired, valid}) {
		t.Fatalf("list after repair: %v, %v", views, err)
	}
}
