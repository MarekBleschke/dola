package command_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/command"
	mealprepcatalog "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/catalog"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/collation"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

// wired is a server built the way ziva builds it, on a database of its own.
type wired struct {
	t      *testing.T
	server http.Handler
	db     *sql.DB
}

func newWired(t *testing.T) *wired {
	t.Helper()
	return newWiredWith(t, nil)
}

// newWiredWith builds the server over catalog, nil for none.
func newWiredWith(t *testing.T, catalog *mealprepcatalog.Catalog) *wired {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	compare, err := collation.New("")
	if err != nil {
		t.Fatal(err)
	}
	return &wired{t: t, server: command.NewServer(fstest.MapFS{}, db, catalog, compare), db: db}
}

// json sends a request that must succeed and decodes its reply into out.
func (w *wired) json(method, path string, body, out any) {
	w.t.Helper()
	rec := w.send(method, path, body)
	if rec.Code >= 300 {
		w.t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body)
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			w.t.Fatalf("%s %s: decoding %s: %v", method, path, rec.Body, err)
		}
	}
}

// send sends a request and returns the reply, whatever it is.
func (w *wired) send(method, path string, body any) *httptest.ResponseRecorder {
	w.t.Helper()
	request := httptest.NewRequest(method, "http://localhost/api"+path, nil)
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			w.t.Fatal(err)
		}
		request = httptest.NewRequest(method, "http://localhost/api"+path, bytes.NewReader(data))
		request.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	w.server.ServeHTTP(rec, request)
	return rec
}

type listItem struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Checked   bool       `json:"checked"`
	CheckedAt *time.Time `json:"checkedAt"`
}
type groceryList struct {
	ID    int64      `json:"id"`
	Items []listItem `json:"items"`
}

func (l groceryList) find(t *testing.T, name string) listItem {
	t.Helper()
	for _, item := range l.Items {
		if item.Name == name {
			return item
		}
	}
	t.Fatalf("no %q in %+v", name, l.Items)
	return listItem{}
}

// shoppingList is a list of items added by hand, none checked.
func (w *wired) shoppingList() groceryList {
	w.t.Helper()
	var list groceryList
	w.json(http.MethodPost, "/grocery-lists", map[string]any{"name": "Sunday shop"}, &list)
	w.json(http.MethodPost, fmt.Sprintf("/grocery-lists/%d/items", list.ID), map[string]any{"text": "milk\nrice\nflour\nYeast"}, &list)
	return list
}

func (w *wired) read(list groceryList) groceryList {
	w.t.Helper()
	var out groceryList
	w.json(http.MethodGet, fmt.Sprintf("/grocery-lists/%d", list.ID), nil, &out)
	return out
}

// check sets one grocery check, with the device's time when at is not empty.
func (w *wired) check(list groceryList, name string, checked bool, at string) {
	w.t.Helper()
	check := map[string]any{"id": list.find(w.t, name).ID, "checked": checked}
	if at != "" {
		check["checkedAt"] = at
	}
	w.json(http.MethodPut, fmt.Sprintf("/grocery-lists/%d/checks", list.ID), map[string]any{"checks": []map[string]any{check}}, nil)
}

func checkedAt(t *testing.T, list groceryList, name string) time.Time {
	t.Helper()
	item := list.find(t, name)
	if !item.Checked || item.CheckedAt == nil {
		t.Fatalf("%s: checked %v at %v, want a check time", name, item.Checked, item.CheckedAt)
	}
	return *item.CheckedAt
}

func TestACheckKeepsTheDevicesTimeToTheMillisecond(t *testing.T) {
	w := newWired(t)
	list := w.shoppingList()
	w.check(list, "milk", true, "2026-11-14T09:05:00.123Z")

	want := time.Date(2026, 11, 14, 9, 5, 0, 123e6, time.UTC)
	if got := checkedAt(t, w.read(list), "milk"); !got.Equal(want) {
		t.Errorf("checkedAt = %v, want %v", got, want)
	}
}

func TestAServerTimedCheckComesAfterEveryCheckOnTheList(t *testing.T) {
	w := newWired(t)
	list := w.shoppingList()
	// A device whose clock runs a day ahead.
	ahead := time.Now().Add(24 * time.Hour).UTC().Format("2006-01-02T15:04:05.000Z")
	w.check(list, "milk", true, ahead)
	w.check(list, "rice", true, "")

	read := w.read(list)
	if milk, rice := checkedAt(t, read, "milk"), checkedAt(t, read, "rice"); !rice.After(milk) {
		t.Errorf("rice at %v should come after milk at %v", rice, milk)
	}
}

func TestAnUncheckedItemHasNoCheckTime(t *testing.T) {
	w := newWired(t)
	list := w.shoppingList()
	w.check(list, "milk", true, "2026-11-14T09:00:00.000Z")
	w.check(list, "milk", false, "")

	if item := w.read(list).find(t, "milk"); item.Checked || item.CheckedAt != nil {
		t.Errorf("milk = %+v, want unchecked without a time", item)
	}
}

func TestCheckingAgainPutsAnItemBackOnTop(t *testing.T) {
	w := newWired(t)
	list := w.shoppingList()
	w.check(list, "rice", true, "")
	w.check(list, "milk", true, "")
	w.check(list, "rice", false, "")
	w.check(list, "rice", true, "")

	read := w.read(list)
	if milk, rice := checkedAt(t, read, "milk"), checkedAt(t, read, "rice"); !rice.After(milk) {
		t.Errorf("rice at %v should come after milk at %v", rice, milk)
	}
}

func TestACheckWithoutATimeLeavesACheckedItemWhereItIs(t *testing.T) {
	w := newWired(t)
	list := w.shoppingList()
	w.check(list, "milk", true, "2026-11-14T09:00:00.000Z")
	w.check(list, "milk", true, "")

	want := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	if got := checkedAt(t, w.read(list), "milk"); !got.Equal(want) {
		t.Errorf("checkedAt = %v, want %v", got, want)
	}
}

func TestChecksMadeBeforeCheckTimesWereKeptHaveNoTime(t *testing.T) {
	w := newWired(t)
	list := w.shoppingList()
	w.check(list, "milk", true, "")
	// A database from before check times were kept holds this check.
	if _, err := w.db.Exec(`UPDATE mealprep_grocery_entries SET checked_at=NULL`); err != nil {
		t.Fatal(err)
	}

	if item := w.read(list).find(t, "milk"); !item.Checked || item.CheckedAt != nil {
		t.Errorf("milk = %+v, want checked without a time", item)
	}
}

func TestAnAddCheckedOnTheDeviceKeepsTheDevicesTime(t *testing.T) {
	w := newWired(t)
	list := w.shoppingList()
	items := fmt.Sprintf("/grocery-lists/%d/items", list.ID)
	w.json(http.MethodPost, items, map[string]any{"text": "eggs", "key": "add-eggs", "checked": true, "checkedAt": "2026-11-14T09:30:00.000Z"}, nil)
	// Sent before, then checked on the device while its reply was lost.
	w.json(http.MethodPost, items, map[string]any{"text": "bread", "key": "add-bread"}, nil)
	w.json(http.MethodPost, items, map[string]any{"text": "bread", "key": "add-bread", "checked": true, "checkedAt": "2026-11-14T09:10:00.000Z"}, nil)

	read := w.read(list)
	if got, want := checkedAt(t, read, "eggs"), time.Date(2026, 11, 14, 9, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("eggs at %v, want %v", got, want)
	}
	if got, want := checkedAt(t, read, "bread"), time.Date(2026, 11, 14, 9, 10, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("bread at %v, want %v", got, want)
	}
}
