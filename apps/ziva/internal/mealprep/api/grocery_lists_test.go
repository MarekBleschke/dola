package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/danielgtaylor/huma/v2/humatest"
)

// groceryMemory keeps grocery lists in memory, with the keys applied to each.
type groceryMemory struct {
	lists map[int64]app.SavedGroceryList
}

func newGroceryMemory(lists ...app.SavedGroceryList) *groceryMemory {
	f := &groceryMemory{lists: map[int64]app.SavedGroceryList{}}
	for _, l := range lists {
		f.lists[l.ID] = l
	}
	return f
}
func (f *groceryMemory) CreateGroceryList(ctx context.Context, l app.SavedGroceryList) (app.SavedGroceryList, error) {
	if id, err := f.GroceryListIDByKey(ctx, l.Key); err == nil {
		return f.lists[id], nil
	}
	l.ID = int64(len(f.lists) + 1)
	for f.lists[l.ID].ID != 0 {
		l.ID++
	}
	f.lists[l.ID] = l
	return l, nil
}
func (f *groceryMemory) GroceryListIDByKey(_ context.Context, key string) (int64, error) {
	for id, l := range f.lists {
		if key != "" && l.Key == key {
			return id, nil
		}
	}
	return 0, app.ErrGroceryListNotFound
}
func (f *groceryMemory) GetGroceryList(_ context.Context, id int64) (app.SavedGroceryList, error) {
	l, ok := f.lists[id]
	if !ok {
		return app.SavedGroceryList{}, app.ErrGroceryListNotFound
	}
	return l, nil
}
func (f *groceryMemory) ListGroceryLists(context.Context) ([]app.SavedGroceryList, error) {
	out := []app.SavedGroceryList{}
	for _, l := range f.lists {
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b app.SavedGroceryList) int { return int(a.ID - b.ID) })
	return out, nil
}
func (f *groceryMemory) UpdateGroceryList(_ context.Context, id int64, change func(*app.SavedGroceryList) error) (app.SavedGroceryList, error) {
	l, ok := f.lists[id]
	if !ok {
		return l, app.ErrGroceryListNotFound
	}
	l.Entries = slices.Clone(l.Entries)
	if err := change(&l); err != nil {
		return f.lists[id], err
	}
	// New entries get the next ids, as the store gives them.
	next := int64(0)
	for _, e := range l.Entries {
		next = max(next, e.ID)
	}
	for i := range l.Entries {
		if l.Entries[i].ID == 0 {
			next++
			l.Entries[i].ID = next
		}
	}
	f.lists[id] = l
	return l, nil
}
func (f *groceryMemory) UpdateGroceryListOnce(ctx context.Context, id int64, key string, change, repeat func(*app.SavedGroceryList) error) (app.SavedGroceryList, error) {
	if slices.Contains(f.lists[id].AppliedKeys, key) {
		if repeat == nil {
			return f.lists[id], nil
		}
		return f.UpdateGroceryList(ctx, id, repeat)
	}
	return f.UpdateGroceryList(ctx, id, func(l *app.SavedGroceryList) error {
		if err := change(l); err != nil {
			return err
		}
		l.AppliedKeys = append(slices.Clone(l.AppliedKeys), key)
		return nil
	})
}
func (f *groceryMemory) DeleteGroceryList(_ context.Context, id int64) error {
	if _, ok := f.lists[id]; !ok {
		return app.ErrGroceryListNotFound
	}
	delete(f.lists, id)
	return nil
}
func TestSavedGroceryListsHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	api.RegisterGroceryLists(a, app.NewGroceryLists(newGroceryMemory(), nil, nil, func() time.Time { return changed }))
	created := a.Post("/grocery-lists", map[string]any{})
	if created.Code != 201 {
		t.Fatalf("%d %s", created.Code, created.Body)
	}
	var l app.GroceryList
	if err := json.Unmarshal(created.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	if l.Name != "Groceries" || l.Items == nil || l.Version.IsZero() {
		t.Fatalf("%s", created.Body)
	}
	path := fmt.Sprintf("/grocery-lists/%d", l.ID)
	if got := a.Get(path); got.Code != 200 {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	if got := a.Get("/grocery-lists"); got.Code != 200 {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	if got := a.Patch(path, map[string]string{"name": "Shop"}); got.Code != 200 {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	if got := a.Patch(path, map[string]string{"name": " "}); got.Code != 422 {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	if got := a.Delete(path); got.Code != 204 {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	if got := a.Get(path); got.Code != 404 {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
}

func TestGroceryChecksHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed, Entries: []app.GroceryEntry{{ID: 1, Name: "Milk"}, {ID: 2, Name: "Bread"}}})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	put := func(checks []app.GroceryCheck) app.GroceryList {
		t.Helper()
		got := a.Put("/grocery-lists/1/checks", map[string]any{"checks": checks})
		var current app.GroceryList
		if got.Code != 200 {
			t.Fatalf("%d %s", got.Code, got.Body)
		}
		if err := json.Unmarshal(got.Body.Bytes(), &current); err != nil {
			t.Fatal(err)
		}
		return current
	}
	checked := func(l app.GroceryList) map[string]bool {
		out := map[string]bool{}
		for _, i := range l.Items {
			out[i.Name] = i.Checked
		}
		return out
	}
	first := put([]app.GroceryCheck{{ID: 1, Checked: true}})
	if !checked(first)["Milk"] || checked(first)["Bread"] || !first.Version.After(changed) {
		t.Fatalf("first %+v", first)
	}
	// The list has changed since that device read it: the next checks still apply.
	if got := a.Patch("/grocery-lists/1", map[string]string{"name": "Renamed"}); got.Code != 200 {
		t.Fatalf("rename %d %s", got.Code, got.Body)
	}
	second := put([]app.GroceryCheck{{ID: 2, Checked: true}, {ID: 99, Checked: true}})
	if second.Name != "Renamed" || len(second.Items) != 2 || !checked(second)["Milk"] || !checked(second)["Bread"] {
		t.Fatalf("second %+v", second)
	}
	// Sending the same checks again is the same as sending them once.
	if again := put([]app.GroceryCheck{{ID: 2, Checked: true}, {ID: 99, Checked: true}}); !checked(again)["Milk"] || !checked(again)["Bread"] {
		t.Fatalf("again %+v", again)
	}
	if got := a.Put("/grocery-lists/2/checks", map[string]any{"checks": []app.GroceryCheck{{ID: 1, Checked: true}}}); got.Code != 404 {
		t.Fatalf("missing list %d %s", got.Code, got.Body)
	}
	operation := a.OpenAPI().Paths["/grocery-lists/{id}/checks"].Put
	if _, ok := operation.Responses["409"]; ok {
		t.Fatal("the checks endpoint must not document a conflict")
	}
	if properties := operation.RequestBody.Content["application/json"].Schema; properties != nil {
		schema := a.OpenAPI().Components.Schemas.SchemaFromRef(properties.Ref)
		if _, ok := schema.Properties["baseVersion"]; ok {
			t.Fatal("the checks request must not take a base version")
		}
		if _, ok := schema.Properties["force"]; ok {
			t.Fatal("the checks request must not take a force flag")
		}
	}
}

func TestGroceryAddWithKeyHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed, Entries: []app.GroceryEntry{{ID: 1, Name: "Milk"}}}, app.SavedGroceryList{ID: 2, Name: "Market", Version: changed})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	addTo := func(id int, body map[string]any) app.GroceryList {
		t.Helper()
		got := a.Post(fmt.Sprintf("/grocery-lists/%d/items", id), body)
		if got.Code != 200 {
			t.Fatalf("%v: %d %s", body, got.Code, got.Body)
		}
		var l app.GroceryList
		if err := json.Unmarshal(got.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	add := func(body map[string]any) app.GroceryList { t.Helper(); return addTo(1, body) }
	names := func(l app.GroceryList) string {
		out := []string{}
		for _, i := range l.Items {
			out = append(out, fmt.Sprintf("%s:%v", i.Name, i.Checked))
		}
		return strings.Join(out, " ")
	}

	first := add(map[string]any{"text": "dish soap", "key": "4b1e"})
	again := add(map[string]any{"text": "dish soap", "key": "4b1e"})
	if names(first) != "dish soap:false Milk:false" || names(again) != names(first) || !again.Version.Equal(first.Version) {
		t.Fatalf("adding with a key twice: first %q, again %q", names(first), names(again))
	}
	// The same key on another grocery list is a different add.
	if market := addTo(2, map[string]any{"text": "dish soap", "key": "4b1e"}); names(market) != "dish soap:false" {
		t.Fatalf("the same key on another list: %q", names(market))
	}
	// The add was checked on the device after a send the server applied: repeating
	// it sets the check on the item it added, without adding it again.
	checkedLater := add(map[string]any{"text": "dish soap", "key": "4b1e", "checked": true})
	if names(checkedLater) != "dish soap:true Milk:false" || !checkedLater.Version.After(again.Version) {
		t.Fatalf("repeating a key checked: %q", names(checkedLater))
	}
	if same := add(map[string]any{"text": "dish soap", "key": "4b1e", "checked": true}); names(same) != names(checkedLater) || !same.Version.Equal(checkedLater.Version) {
		t.Fatalf("repeating a key with its check unchanged: %q", names(same))
	}
	if checked := add(map[string]any{"text": "bread\neggs", "key": "77aa", "checked": true}); names(checked) != "bread:true eggs:true dish soap:true Milk:false" {
		t.Fatalf("adding checked: %q", names(checked))
	}
	// Without a key, every add is applied.
	add(map[string]any{"text": "2 lemons"})
	plain := add(map[string]any{"text": "2 lemons"})
	if names(plain) != "lemons:false bread:true eggs:true dish soap:true Milk:false" || *plain.Items[0].Amount != 4 {
		t.Fatalf("adding without a key: %q", names(plain))
	}
	// A read names the keys already applied, so a device can tell which of its
	// waiting adds the list already holds.
	read := a.Get("/grocery-lists/1")
	var keys struct {
		AppliedKeys []string `json:"appliedKeys"`
	}
	if err := json.Unmarshal(read.Body.Bytes(), &keys); err != nil || strings.Join(keys.AppliedKeys, " ") != "4b1e 77aa" {
		t.Fatalf("applied keys on a read: %s", read.Body)
	}
}

func TestGroceryEditingHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed, Entries: []app.GroceryEntry{{ID: 1, Name: "Milk"}}})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	if got := a.Post("/grocery-lists/1/items", map[string]string{"text": "dish soap"}); got.Code != 200 {
		t.Fatalf("add %d %s", got.Code, got.Body)
	}
	if got := a.Post("/grocery-lists/1/items", map[string]string{"text": strings.Repeat("soap\n", 51)}); got.Code != 422 || !strings.Contains(got.Body.String(), "50") {
		t.Fatalf("too many %d %s", got.Code, got.Body)
	}
	preview := a.Post("/grocery-lists/1/items/preview", map[string]string{"text": "- 500ml milk\ncups flour"})
	var lines []map[string]any
	if err := json.Unmarshal(preview.Body.Bytes(), &lines); err != nil {
		t.Fatalf("preview %d %s", preview.Code, preview.Body)
	}
	if preview.Code != 200 || len(lines) != 2 || lines[0]["name"] != "milk" || lines[0]["amount"] != 500.0 || lines[0]["unit"] != "ml" || fmt.Sprint(lines[0]["warnings"]) != "[]" || fmt.Sprint(lines[1]["warnings"]) == "[]" {
		t.Fatalf("preview %d %s", preview.Code, preview.Body)
	}
	if got := a.Post("/grocery-lists/2/items/preview", map[string]string{"text": "milk"}); got.Code != 404 {
		t.Fatalf("preview unknown list %d %s", got.Code, got.Body)
	}
	if got := a.Post("/grocery-lists/1/items/preview", map[string]string{"text": strings.Repeat("soap\n", 51)}); got.Code != 422 {
		t.Fatalf("preview too many %d %s", got.Code, got.Body)
	}
	if got := a.Post("/grocery-lists/1/items/preview", map[string]string{"text": " \n"}); got.Code != 422 {
		t.Fatalf("preview empty %d %s", got.Code, got.Body)
	}
	removed := a.Delete("/grocery-lists/1/items/1")
	var result app.GroceryRemoval
	if err := json.Unmarshal(removed.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if removed.Code != 200 || result.UndoToken == "" {
		t.Fatalf("remove %d %s", removed.Code, removed.Body)
	}
	if got := a.Post("/grocery-lists/1/undo", map[string]string{"token": result.UndoToken}); got.Code != 200 {
		t.Fatalf("undo %d %s", got.Code, got.Body)
	}
	if got := a.Post("/grocery-lists/1/undo", map[string]string{"token": result.UndoToken}); got.Code != 422 {
		t.Fatalf("reused undo %d %s", got.Code, got.Body)
	}
}

func TestGroceryRemoveWithKeyHTTPContract(t *testing.T) {
	_, a := humatest.New(t)
	memory := newGroceryMemory(app.SavedGroceryList{ID: 1, Name: "Shop", Version: changed, Entries: []app.GroceryEntry{{ID: 1, Name: "Milk"}, {ID: 2, Name: "Bread", Position: 1}}})
	api.RegisterGroceryLists(a, app.NewGroceryLists(memory, nil, nil, func() time.Time { return changed }))
	decode := func(code int, body []byte, into any) {
		t.Helper()
		if code != 200 {
			t.Fatalf("%d %s", code, body)
		}
		if err := json.Unmarshal(body, into); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(path string) app.GroceryRemoval {
		t.Helper()
		got := a.Delete(path)
		var r app.GroceryRemoval
		decode(got.Code, got.Body.Bytes(), &r)
		return r
	}
	undo := func(body map[string]any) app.GroceryList {
		t.Helper()
		got := a.Post("/grocery-lists/1/undo", body)
		var l app.GroceryList
		decode(got.Code, got.Body.Bytes(), &l)
		return l
	}
	names := func(l app.GroceryList) string {
		out := []string{}
		for _, i := range l.Items {
			out = append(out, i.Name)
		}
		return strings.Join(out, " ")
	}

	first := remove("/grocery-lists/1/items/1?key=r1")
	if names(first.List) != "Bread" || first.UndoToken == "" {
		t.Fatalf("keyed removal: %q token %q", names(first.List), first.UndoToken)
	}
	// Milk is added again elsewhere; the removal sent again after a lost reply
	// must not remove it a second time.
	if got := a.Post("/grocery-lists/1/items", map[string]string{"text": "Milk"}); got.Code != 200 {
		t.Fatalf("add %d %s", got.Code, got.Body)
	}
	again := remove("/grocery-lists/1/items/3?key=r1")
	if names(again.List) != "Milk Bread" {
		t.Fatalf("keyed removal sent again: %q", names(again.List))
	}
	if again.UndoToken != first.UndoToken {
		t.Fatalf("keyed removal sent again answers its first undo: %q, want %q", again.UndoToken, first.UndoToken)
	}
	// Removing an item that is already gone succeeds and changes nothing.
	before, _ := memory.GetGroceryList(context.Background(), 1)
	gone := remove("/grocery-lists/1/items/99?key=r2")
	if names(gone.List) != "Milk Bread" || !gone.List.Version.Equal(before.Version) || gone.UndoToken != "" {
		t.Fatalf("keyed removal of a missing item: %q token %q", names(gone.List), gone.UndoToken)
	}
	if got := a.Delete("/grocery-lists/1/items/99"); got.Code != 404 {
		t.Fatalf("removal of a missing item without a key: %d", got.Code)
	}
	if got := a.Delete("/grocery-lists/9/items/1?key=r3"); got.Code != 404 {
		t.Fatalf("keyed removal on a missing list: %d", got.Code)
	}

	// Undo names the removal by its key, so a device that sent the removal
	// offline can undo it without having seen the reply; with a key of its own
	// it is applied once.
	restored := undo(map[string]any{"removal": "r1", "key": "u1"})
	if names(restored) != "Milk Bread" {
		t.Fatalf("undo by removal key: %q", names(restored))
	}
	if repeated := undo(map[string]any{"removal": "r1", "key": "u1"}); names(repeated) != names(restored) || !repeated.Version.Equal(restored.Version) {
		t.Fatalf("keyed undo sent again: %q", names(repeated))
	}
	if got := a.Post("/grocery-lists/1/undo", map[string]any{"removal": "r1", "key": "u2"}); got.Code != 422 {
		t.Fatalf("undo of an undone removal: %d %s", got.Code, got.Body)
	}
	if got := a.Post("/grocery-lists/1/undo", map[string]any{"removal": "r2", "key": "u3"}); got.Code != 422 {
		t.Fatalf("undo of a removal that removed nothing: %d %s", got.Code, got.Body)
	}
}
