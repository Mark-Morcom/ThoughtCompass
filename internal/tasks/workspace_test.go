package tasks

import (
	"path/filepath"
	"testing"

	"thoughtcompass/internal/db"
)

const testWorkspacePayload = `{"version":1,"sidebar":{"visible":true,"width":240},"editor":{"id":"main-editor","groupId":"main","kind":"home","listID":"","mode":"planned"}}`

func TestWorkspaceSessionPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.db")
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(d)
	initial, err := s.WorkspaceSession()
	if err != nil || initial.Revision != 0 || initial.Payload != "" {
		t.Fatalf("initial session: %+v, %v", initial, err)
	}
	revision, err := s.SaveWorkspaceSession(testWorkspacePayload, initial.Revision)
	if err != nil || revision != 1 {
		t.Fatalf("save: revision=%d err=%v", revision, err)
	}
	d.Close()
	d, err = db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	restored, err := NewService(d).WorkspaceSession()
	if err != nil || restored.Payload != testWorkspacePayload || restored.Revision != 1 {
		t.Fatalf("restored session: %+v, %v", restored, err)
	}
}

func TestWorkspaceSessionRejectsStaleWrites(t *testing.T) {
	s, done := svc(t)
	defer done()
	if _, err := s.SaveWorkspaceSession(testWorkspacePayload, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveWorkspaceSession(testWorkspacePayload, 0); err == nil {
		t.Fatal("stale session overwrote newer revision")
	}
	current, err := s.WorkspaceSession()
	if err != nil || current.Revision != 1 {
		t.Fatalf("stale write changed revision: %+v, %v", current, err)
	}
}

func TestWorkspaceSessionValidation(t *testing.T) {
	s, done := svc(t)
	defer done()
	for _, payload := range []string{
		`{`, `{}`, `null`,
		`{"version":99}`, `{"version":1,"sidebar":{"visible":true,"width":9999}}`,
		`{"version":1,"sidebar":{"visible":true,"width":240},"editor":{"id":"main-editor","groupId":"main","kind":"unknown"}}`,
	} {
		if _, err := s.SaveWorkspaceSession(payload, 0); err == nil {
			t.Fatalf("accepted invalid payload: %s", payload)
		}
	}
	current, err := s.WorkspaceSession()
	if err != nil || current.Revision != 0 {
		t.Fatalf("invalid write changed session: %+v, %v", current, err)
	}
}
