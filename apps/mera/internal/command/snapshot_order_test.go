package command_test

import (
	"net/http"
	"path/filepath"
	"slices"
	"testing"
)

func snapshotOrder(t *testing.T, server http.Handler, month string) []string {
	t.Helper()
	var ids []string
	for _, entry := range readSnapshot(t, server, month).Entries {
		ids = append(ids, entry.Item.ID)
	}
	return ids
}

func TestSnapshotItemOrderSurvivesRestartAndKeepsOtherItemsInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mera.db")
	server, closeDB := snapshotServer(t, path)
	for _, item := range []string{"c", "a", "b", "z"} {
		requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/"+item, `{"name":"`+item+`","kind":"account","activeFrom":"2028-02"}`), http.StatusNoContent)
	}
	if got := snapshotOrder(t, server, "2028-02"); !slices.Equal(got, []string{"c", "a", "b", "z"}) {
		t.Fatalf("order = %v, want new items last", got)
	}
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-item-order", `{"itemIds":["b","c"]}`), http.StatusNoContent)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-item-order", `{"itemIds":["b","c"]}`), http.StatusNoContent)
	closeDB()

	server, closeDB = snapshotServer(t, path)
	defer closeDB()
	if got := snapshotOrder(t, server, "2028-05"); !slices.Equal(got, []string{"b", "a", "c", "z"}) {
		t.Fatalf("order = %v, want b and c swapped around a", got)
	}
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-item-order", `{"itemIds":["a","a"]}`), http.StatusUnprocessableEntity)
	requireStatus(t, request(server, http.MethodPut, "/api/snapshot-item-order", `{"itemIds":["a","missing"]}`), http.StatusConflict)
	if got := snapshotOrder(t, server, "2028-02"); !slices.Equal(got, []string{"b", "a", "c", "z"}) {
		t.Fatalf("order = %v, want a rejected reorder to change nothing", got)
	}
}
