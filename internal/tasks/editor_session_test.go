package tasks

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"thoughtcompass/internal/db"
)

func editorEntry(id string) map[string]any {
	return map[string]any{"id": id, "groupId": "main", "kind": "calendar", "listID": "", "mode": "planned", "context": map[string]any{}}
}

func editorPayload(t *testing.T, mutate func(map[string]any)) string {
	t.Helper()
	state := map[string]any{"version": 2, "sidebar": map[string]any{"visible": false, "width": 240}, "editors": []any{editorEntry("one"), editorEntry("two")}, "activeId": "two", "closed": []any{}}
	if mutate != nil {
		mutate(state)
	}
	payload, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func TestEditorSessionV2Persistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.db")
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(d)
	payload := editorPayload(t, func(state map[string]any) {
		editors := state["editors"].([]any)
		editors[0].(map[string]any)["context"] = map[string]any{"calendar": map[string]any{"mode": "week", "cursor": "2026-12-01"}}
		editors[1].(map[string]any)["context"] = map[string]any{"calendar": map[string]any{"mode": "agenda", "cursor": "2027-03-01"}}
	})
	if revision, err := s.SaveWorkspaceSession(payload, 0); err != nil || revision != 1 {
		t.Fatalf("save: %d %v", revision, err)
	}
	if _, err := s.SaveWorkspaceSession(payload, 0); err == nil {
		t.Fatal("stale v2 session accepted")
	}
	d.Close()
	d, err = db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	restored, err := NewService(d).WorkspaceSession()
	if err != nil || restored.Revision != 1 || restored.Payload != payload {
		t.Fatalf("restore: %+v %v", restored, err)
	}
}

func TestEditorSessionV2Validation(t *testing.T) {
	s, done := svc(t)
	defer done()
	for name, mutate := range map[string]func(map[string]any){
		"missing active":     func(state map[string]any) { delete(state, "activeId") },
		"unknown active":     func(state map[string]any) { state["activeId"] = "missing" },
		"duplicate identity": func(state map[string]any) { state["editors"].([]any)[1].(map[string]any)["id"] = "one" },
		"duplicate closed":   func(state map[string]any) { state["closed"] = []any{editorEntry("one")} },
		"null editors":       func(state map[string]any) { state["editors"] = nil },
		"null context":       func(state map[string]any) { state["editors"].([]any)[0].(map[string]any)["context"] = nil },
		"array context":      func(state map[string]any) { state["editors"].([]any)[0].(map[string]any)["context"] = []any{} },
		"oversized context": func(state map[string]any) {
			state["editors"].([]any)[0].(map[string]any)["context"] = map[string]any{"draft": strings.Repeat("x", 32769)}
		},
		"wrong group": func(state map[string]any) { state["editors"].([]any)[0].(map[string]any)["groupId"] = "split" },
		"too many editors": func(state map[string]any) {
			list := []any{}
			for i := 0; i < 65; i++ {
				list = append(list, editorEntry(fmt.Sprint(i)))
			}
			state["editors"] = list
		},
		"too many closed": func(state map[string]any) {
			list := []any{}
			for i := 0; i < 11; i++ {
				list = append(list, editorEntry(fmt.Sprint(i)))
			}
			state["closed"] = list
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := s.SaveWorkspaceSession(editorPayload(t, mutate), 0); err == nil {
				t.Fatal("invalid session accepted")
			}
		})
	}
	if _, err := s.SaveWorkspaceSession(strings.Repeat("x", 262145), 0); err == nil {
		t.Fatal("oversized payload accepted")
	}
}

func TestEditorSessionV2EmptyAndFutureEditors(t *testing.T) {
	s, done := svc(t)
	defer done()
	empty := editorPayload(t, func(state map[string]any) { state["editors"] = []any{}; state["activeId"] = nil })
	if _, err := s.SaveWorkspaceSession(empty, 0); err != nil {
		t.Fatal(err)
	}
	future := editorPayload(t, func(state map[string]any) { state["editors"].([]any)[0].(map[string]any)["kind"] = "future-tool" })
	if _, err := s.SaveWorkspaceSession(future, 1); err != nil {
		t.Fatal(err)
	}
}
