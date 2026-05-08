package main

import "testing"

func ai(value string) amazonItem { return amazonItem{ID: value, Value: value} }
func hi(id, name string, complete bool) HAItem {
	return HAItem{ID: id, Name: name, Complete: complete}
}

func prevHA(names ...string) map[string]HAItem {
	m := make(map[string]HAItem, len(names))
	for i, n := range names {
		m[n] = hi(string(rune('1'+i)), n, false)
	}
	return m
}

func TestDiffFirstRun(t *testing.T) {
	// Alexa has milk+eggs; HA has milk+butter.
	// First sync should add eggs to HA and butter to Alexa.
	currentAlexa := map[string]amazonItem{
		"milk": ai("milk"),
		"eggs": ai("eggs"),
	}
	currentHAInc := map[string]HAItem{
		"milk":   hi("1", "milk", false),
		"butter": hi("2", "butter", false),
	}

	a := diffBidirectional(nil, currentAlexa, nil, currentHAInc, map[string]HAItem{})

	if len(a.addToHA) != 1 || a.addToHA[0] != "eggs" {
		t.Errorf("addToHA: got %v, want [eggs]", a.addToHA)
	}
	if len(a.addToAlexa) != 1 || a.addToAlexa[0] != "butter" {
		t.Errorf("addToAlexa: got %v, want [butter]", a.addToAlexa)
	}
	if len(a.completeInHA) != 0 || len(a.deleteFromAlexa) != 0 {
		t.Errorf("first run should not complete or delete anything")
	}
}

func TestDiffAlexaAddition(t *testing.T) {
	prevAlexa := map[string]amazonItem{"milk": ai("milk")}
	currentAlexa := map[string]amazonItem{"milk": ai("milk"), "cheese": ai("cheese")}

	a := diffBidirectional(prevAlexa, currentAlexa, prevHA("milk"), map[string]HAItem{"milk": hi("1", "milk", false)}, map[string]HAItem{})

	if len(a.addToHA) != 1 || a.addToHA[0] != "cheese" {
		t.Errorf("addToHA: got %v, want [cheese]", a.addToHA)
	}
}

func TestDiffAlexaDeletion(t *testing.T) {
	prevAlexa := map[string]amazonItem{"milk": ai("milk"), "eggs": ai("eggs")}
	currentAlexa := map[string]amazonItem{"eggs": ai("eggs")}
	currentHAInc := map[string]HAItem{
		"milk": hi("1", "milk", false),
		"eggs": hi("2", "eggs", false),
	}

	a := diffBidirectional(prevAlexa, currentAlexa, prevHA("milk", "eggs"), currentHAInc, map[string]HAItem{})

	if len(a.completeInHA) != 1 || a.completeInHA[0].Name != "milk" {
		t.Errorf("completeInHA: got %v, want [milk]", a.completeInHA)
	}
}

func TestDiffHAAddition(t *testing.T) {
	prevAlexa := map[string]amazonItem{"milk": ai("milk")}
	currentAlexa := map[string]amazonItem{"milk": ai("milk")}
	currentHAInc := map[string]HAItem{
		"milk":   hi("1", "milk", false),
		"butter": hi("2", "butter", false),
	}

	a := diffBidirectional(prevAlexa, currentAlexa, prevHA("milk"), currentHAInc, map[string]HAItem{})

	if len(a.addToAlexa) != 1 || a.addToAlexa[0] != "butter" {
		t.Errorf("addToAlexa: got %v, want [butter]", a.addToAlexa)
	}
}

func TestDiffHADeletion(t *testing.T) {
	// Item deleted from HA entirely (not just completed) → delete from Alexa.
	milkItem := amazonItem{ID: "a1", Value: "milk"}
	prevAlexa := map[string]amazonItem{"milk": milkItem}
	currentAlexa := map[string]amazonItem{"milk": milkItem}

	// milk gone from both currentHAInc and currentHAComp
	a := diffBidirectional(prevAlexa, currentAlexa, prevHA("milk"), map[string]HAItem{}, map[string]HAItem{})

	if len(a.deleteFromAlexa) != 1 || a.deleteFromAlexa[0].Value != "milk" {
		t.Errorf("deleteFromAlexa: got %v, want [milk]", a.deleteFromAlexa)
	}
}

func TestDiffHACompletion(t *testing.T) {
	milkItem := amazonItem{ID: "a1", Value: "milk"}
	prevAlexa := map[string]amazonItem{"milk": milkItem}
	currentAlexa := map[string]amazonItem{"milk": milkItem}
	currentHAComp := map[string]HAItem{"milk": hi("1", "milk", true)}

	a := diffBidirectional(prevAlexa, currentAlexa, prevHA("milk"), map[string]HAItem{}, currentHAComp)

	if len(a.deleteFromAlexa) != 1 || a.deleteFromAlexa[0].Value != "milk" {
		t.Errorf("deleteFromAlexa: got %v, want [milk]", a.deleteFromAlexa)
	}
	if len(a.addToHA) != 0 {
		t.Errorf("addToHA should be empty when item is completed in HA, got %v", a.addToHA)
	}
}

func TestDiffNoChanges(t *testing.T) {
	prevAlexa := map[string]amazonItem{"milk": ai("milk")}
	currentAlexa := map[string]amazonItem{"milk": ai("milk")}
	currentHAInc := map[string]HAItem{"milk": hi("1", "milk", false)}

	a := diffBidirectional(prevAlexa, currentAlexa, prevHA("milk"), currentHAInc, map[string]HAItem{})

	if len(a.addToHA)+len(a.completeInHA)+len(a.addToAlexa)+len(a.deleteFromAlexa) != 0 {
		t.Errorf("expected no actions, got %+v", a)
	}
}

func TestDiffEmpty(t *testing.T) {
	a := diffBidirectional(map[string]amazonItem{}, map[string]amazonItem{}, map[string]HAItem{}, map[string]HAItem{}, map[string]HAItem{})
	if len(a.addToHA)+len(a.completeInHA)+len(a.addToAlexa)+len(a.deleteFromAlexa) != 0 {
		t.Errorf("empty diff should produce no actions")
	}
}
