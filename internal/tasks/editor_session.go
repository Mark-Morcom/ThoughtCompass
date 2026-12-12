package tasks

import (
	"encoding/json"
	"errors"
	"regexp"
)

type editorSessionEntry struct {
	ID      string          `json:"id"`
	GroupID string          `json:"groupId"`
	Kind    string          `json:"kind"`
	ListID  *string         `json:"listID"`
	Mode    string          `json:"mode"`
	Context json.RawMessage `json:"context"`
}

var editorKindPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

func validateEditorSession(payload string) error {
	var state struct {
		Sidebar struct {
			Visible *bool `json:"visible"`
			Width   int   `json:"width"`
		} `json:"sidebar"`
		Editors  []editorSessionEntry `json:"editors"`
		Closed   []editorSessionEntry `json:"closed"`
		ActiveID *string              `json:"activeId"`
	}
	if err := json.Unmarshal([]byte(payload), &state); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &fields); err != nil {
		return err
	}
	if _, ok := fields["activeId"]; !ok {
		return errors.New("active editor is missing")
	}
	if state.Sidebar.Visible == nil || state.Sidebar.Width < 200 || state.Sidebar.Width > 360 || state.Editors == nil || state.Closed == nil || len(state.Editors) > 64 || len(state.Closed) > 10 {
		return errors.New("invalid editor session layout")
	}
	ids := map[string]bool{}
	for _, editor := range append(append([]editorSessionEntry{}, state.Editors...), state.Closed...) {
		if editor.ID == "" || len(editor.ID) > 100 || ids[editor.ID] || editor.GroupID != "main" || !editorKindPattern.MatchString(editor.Kind) || editor.ListID == nil || len(*editor.ListID) > 100 || (editor.Kind == "list" && *editor.ListID == "") || (editor.Mode != "planned" && editor.Mode != "activity") || len(editor.Context) > 32768 {
			return errors.New("invalid editor descriptor")
		}
		var context map[string]json.RawMessage
		if err := json.Unmarshal(editor.Context, &context); err != nil || context == nil {
			return errors.New("invalid editor context")
		}
		ids[editor.ID] = true
	}
	if len(state.Editors) == 0 {
		if state.ActiveID != nil {
			return errors.New("empty session has active editor")
		}
		return nil
	}
	if state.ActiveID != nil {
		for _, editor := range state.Editors {
			if editor.ID == *state.ActiveID {
				return nil
			}
		}
	}
	return errors.New("active editor not found")
}
