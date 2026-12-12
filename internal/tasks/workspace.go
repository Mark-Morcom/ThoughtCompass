package tasks

import (
	"encoding/json"
	"errors"
)

type WorkspaceSession struct {
	Payload  string `json:"payload"`
	Revision int64  `json:"revision"`
}

func (s *Service) WorkspaceSession() (WorkspaceSession, error) {
	return s.EnvironmentSession("everything")
}

func (s *Service) SaveWorkspaceSession(payload string, revision int64) (int64, error) {
	return s.SaveEnvironmentSession("everything", payload, revision)
}

func validateWorkspaceSession(payload string, revision int64) error {
	if len(payload) > 262144 || revision < 0 {
		return errors.New("invalid workspace session size or revision")
	}
	var header struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal([]byte(payload), &header); err != nil {
		return err
	}
	if header.Version == 2 {
		return validateEditorSession(payload)
	}
	var state struct {
		Version int `json:"version"`
		Sidebar struct {
			Visible *bool `json:"visible"`
			Width   int   `json:"width"`
		} `json:"sidebar"`
		Editor struct {
			ID      string `json:"id"`
			GroupID string `json:"groupId"`
			Kind    string `json:"kind"`
			ListID  *string `json:"listID"`
			Mode    string `json:"mode"`
		} `json:"editor"`
	}
	if err := json.Unmarshal([]byte(payload), &state); err != nil {
		return err
	}
	if state.Version != 1 || state.Sidebar.Visible == nil || state.Sidebar.Width < 200 || state.Sidebar.Width > 360 || state.Editor.ID != "main-editor" || state.Editor.GroupID != "main" || state.Editor.ListID == nil || len(*state.Editor.ListID) > 100 || (state.Editor.Kind == "list" && *state.Editor.ListID == "") {
		return errors.New("unsupported workspace session")
	}
	switch state.Editor.Kind {
	case "home", "dashboard", "list", "all", "today", "completed", "search", "settings", "board", "calendar", "gantt":
	default:
		return errors.New("unknown editor kind")
	}
	if state.Editor.Mode != "planned" && state.Editor.Mode != "activity" {
		return errors.New("unknown timeline mode")
	}
	return nil
}
