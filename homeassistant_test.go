package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func haServer(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	calls := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") == "" {
			t.Error("missing Authorization header")
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/services/todo/get_items":
			json.NewEncoder(w).Encode(map[string]any{
				"changed_states": []any{},
				"service_response": map[string]any{
					"todo.shopping_list": map[string]any{
						"items": []map[string]any{
							{"uid": "1", "summary": "Milk", "status": "needs_action"},
							{"uid": "2", "summary": "Bread", "status": "completed"},
						},
					},
				},
			})
		case r.Method == "POST" && r.URL.Path == "/api/services/todo/add_item":
			w.WriteHeader(http.StatusOK)
		case r.Method == "POST" && r.URL.Path == "/api/services/todo/update_item":
			w.WriteHeader(http.StatusOK)
		case r.Method == "GET" && r.URL.Path == "/api/states":
			json.NewEncoder(w).Encode([]map[string]any{
				{"entity_id": "todo.shopping_list", "state": "0"},
				{"entity_id": "todo.groceries", "state": "3"},
				{"entity_id": "light.bedroom", "state": "on"},
			})
		case r.Method == "POST" && r.URL.Path == "/api/services/persistent_notification/create":
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	return srv, calls
}

func haCfg(url string) *Config {
	return &Config{HAUrl: url, HAToken: "tok", HAList: "todo.shopping_list"}
}

func TestHAGetList(t *testing.T) {
	srv, _ := haServer(t)
	defer srv.Close()

	items, err := HAGetList(haCfg(srv.URL))
	if err != nil {
		t.Fatalf("HAGetList: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("got %d items, want 2", len(items))
	}
	if items[0].Name != "Milk" || items[0].Complete {
		t.Errorf("unexpected item[0]: %+v", items[0])
	}
	if items[1].Name != "Bread" || !items[1].Complete {
		t.Errorf("unexpected item[1]: %+v", items[1])
	}
}

func TestHAAddItem(t *testing.T) {
	srv, calls := haServer(t)
	defer srv.Close()

	if err := HAAddItem(haCfg(srv.URL), "Cheese"); err != nil {
		t.Fatalf("HAAddItem: %v", err)
	}
	found := false
	for _, c := range *calls {
		if c == "POST /api/services/todo/add_item" {
			found = true
		}
	}
	if !found {
		t.Errorf("add_item not called, calls: %v", *calls)
	}
}

func TestHACompleteItem(t *testing.T) {
	srv, calls := haServer(t)
	defer srv.Close()

	if err := HACompleteItem(haCfg(srv.URL), "uid-1"); err != nil {
		t.Fatalf("HACompleteItem: %v", err)
	}
	found := false
	for _, c := range *calls {
		if c == "POST /api/services/todo/update_item" {
			found = true
		}
	}
	if !found {
		t.Errorf("update_item not called, calls: %v", *calls)
	}
}

func TestHAGetTodoEntities(t *testing.T) {
	srv, _ := haServer(t)
	defer srv.Close()

	entities, err := HAGetTodoEntities(haCfg(srv.URL))
	if err != nil {
		t.Fatalf("HAGetTodoEntities: %v", err)
	}
	if len(entities) != 2 {
		t.Errorf("got %d entities, want 2 (todo.* only)", len(entities))
	}
	if entities[0] != "todo.shopping_list" || entities[1] != "todo.groceries" {
		t.Errorf("unexpected entities: %v", entities)
	}
}

func TestHASendNotification(t *testing.T) {
	srv, _ := haServer(t)
	defer srv.Close()

	if err := HASendNotification(haCfg(srv.URL), "Test", "message"); err != nil {
		t.Fatalf("HASendNotification: %v", err)
	}
}
