package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetShoppingList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") == "" {
			t.Error("expected Cookie header")
		}
		json.NewEncoder(w).Encode(map[string]any{
			"list-id-abc": map[string]any{
				"listInfo": map[string]any{"defaultList": true},
				"listItems": []map[string]any{
					{"id": "1", "value": "Milk", "completed": false},
					{"id": "2", "value": "Eggs", "completed": false},
					{"id": "3", "value": "Done item", "completed": true},
				},
			},
		})
	}))
	defer srv.Close()

	cfg := &Config{
		AmazonURL: srv.URL,
		Cookies:   map[string]string{"session-token": "test"},
	}

	items, listID, err := GetShoppingList(cfg)
	if err != nil {
		t.Fatalf("GetShoppingList: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("got %d items, want 2 (completed item should be excluded)", len(items))
	}
	if items[0].Value != "Milk" {
		t.Errorf("got %q, want Milk", items[0].Value)
	}
	if listID != "list-id-abc" {
		t.Errorf("got listID %q, want list-id-abc", listID)
	}
	// ListID should be backfilled from the map key.
	if items[0].ListID != "list-id-abc" {
		t.Errorf("item.ListID = %q, want list-id-abc", items[0].ListID)
	}
}

func TestAddAmazonItem(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := &Config{AmazonURL: srv.URL, Cookies: map[string]string{"s": "t"}}
	if err := AddAmazonItem(cfg, "list-123", "butter"); err != nil {
		t.Fatalf("AddAmazonItem: %v", err)
	}
	if gotMethod != "POST" {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/alexashoppinglists/api/addlistitem/list-123" {
		t.Errorf("path = %q", gotPath)
	}
	if gotBody["value"] != "butter" {
		t.Errorf("body value = %v, want butter", gotBody["value"])
	}
}

func TestDeleteAmazonItem(t *testing.T) {
	var gotMethod string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := &Config{AmazonURL: srv.URL, Cookies: map[string]string{"s": "t"}}
	item := amazonItem{ID: "item-1", ListID: "list-123", Value: "butter"}
	if err := DeleteAmazonItem(cfg, item); err != nil {
		t.Fatalf("DeleteAmazonItem: %v", err)
	}
	if gotMethod != "DELETE" {
		t.Errorf("method = %q, want DELETE", gotMethod)
	}
	if gotBody["id"] != "item-1" || gotBody["value"] != "butter" {
		t.Errorf("body = %v", gotBody)
	}
}

func TestGetShoppingListAuthError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/ap/signin", http.StatusFound)
	}))
	defer srv.Close()

	cfg := &Config{AmazonURL: srv.URL, Cookies: map[string]string{"x": "y"}}
	_, _, err := GetShoppingList(cfg)
	if err == nil {
		t.Error("expected error on auth redirect")
	}
}
