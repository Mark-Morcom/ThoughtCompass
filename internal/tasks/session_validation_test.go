package tasks

import "testing"

// The exact payloads the string-id frontend sends must pass validation —
// regression test for the int64 validation struct escape.
func TestSessionValidationAcceptsStringIDs(t *testing.T) {
	s, done := svc(t)
	defer done()
	payload := `{"version":2,"sidebar":{"visible":true,"width":260},"editors":[{"id":"e1","groupId":"main","kind":"home","listID":"","mode":"planned","context":{}},{"id":"e2","groupId":"main","kind":"list","listID":"aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa","mode":"planned","context":{}}],"activeId":"e1","closed":[]}`
	rev, err := s.SaveWorkspaceSession(payload, 0)
	if err != nil {
		t.Fatalf("string-id payload rejected: %v", err)
	}
	if rev != 1 {
		t.Fatalf("revision %d", rev)
	}
	intPayload := `{"version":2,"sidebar":{"visible":true,"width":260},"editors":[{"id":"e1","groupId":"main","kind":"home","listID":0,"mode":"planned","context":{}}],"activeId":"e1","closed":[]}`
	if _, err := s.SaveWorkspaceSession(intPayload, 1); err == nil {
		t.Fatal("integer listID accepted — validation is not enforcing string identity")
	}
}
