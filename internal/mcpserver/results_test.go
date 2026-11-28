package mcpserver

import (
	"encoding/json"
	"testing"
)

func TestShowResults(t *testing.T) {
	session, events := testSession(t)
	call(t, session, "new_map", map[string]any{"width": 256, "height": 256}, false)
	call(t, session, "draw", map[string]any{"kind": "raw", "item": 101, "points": []any{map[string]any{"x": 10, "y": 10, "z": 7}, map[string]any{"x": 12, "y": 11, "z": 7}}}, false)

	text, _ := call(t, session, "find_items", map[string]any{"ids": []int{101}, "show": true}, false)
	var found findShown
	if err := json.Unmarshal([]byte(text), &found); err != nil || !found.Shown || len(found.Results) != 2 {
		t.Fatalf("find_items: %s", text)
	}
	last := (*events)[len(*events)-1]
	if last.Kind != EventResults || last.Results == nil || len(last.Results.Items) != 2 || last.Results.Items[1].Pos.X != 12 {
		t.Fatalf("find event %+v", last)
	}

	call(t, session, "show_results", map[string]any{"title": "Spots", "items": []any{map[string]any{"pos": map[string]any{"x": 5, "y": 6, "z": 7}, "label": "here", "detail": "a note"}}}, false)
	last = (*events)[len(*events)-1]
	if last.Kind != EventResults || last.Results.Title != "Spots" || len(last.Results.Items) != 1 || last.Results.Items[0].Label != "here" || last.Results.Items[0].Pos.Y != 6 {
		t.Fatalf("show event %+v", last)
	}
	call(t, session, "show_results", map[string]any{"title": "Bad", "items": []any{map[string]any{"pos": map[string]any{"x": 5, "y": 6, "z": 16}}}}, true)
}

func TestShowResultsWithoutWindow(t *testing.T) {
	server := testServer(t, true, nil)
	server.standalone = true
	session := connect(t, server.newMCPServer())
	call(t, session, "new_map", map[string]any{"width": 256, "height": 256}, false)
	call(t, session, "show_results", map[string]any{"title": "Spots", "items": []any{}}, true)
	text, _ := call(t, session, "find_items", map[string]any{"ids": []int{101}, "show": true}, false)
	var found findShown
	if err := json.Unmarshal([]byte(text), &found); err != nil || found.Shown || found.Warning == "" {
		t.Fatalf("find_items: %s", text)
	}
}
