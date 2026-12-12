package tasks

import (
	"path/filepath"
	"testing"
	"time"

	"thoughtcompass/internal/db"
)

func svc(t *testing.T) (*Service, func()) {
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	return NewService(d), func() { d.Close() }
}

func TestSettings(t *testing.T) {
	s, done := svc(t)
	defer done()
	if v, _ := s.Setting("capacity"); v != "" {
		t.Fatalf("default = %q", v)
	}
	if err := s.SetCapacity("low"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCapacity("bogus"); err == nil {
		t.Fatal("expected invalid capacity error")
	}
	m, _ := s.AllSettings()
	if m["capacity"] != "low" {
		t.Fatalf("settings = %v", m)
	}
}

func TestFocusAndLastOpened(t *testing.T) {
	s, done := svc(t)
	defer done()
	l := mustList(t, s, "L")
	a := mustTask(t, s, l.ID, nil, "a")
	b := mustTask(t, s, l.ID, nil, "b")

	if err := s.SetFocus(a.ID, true); err != nil {
		t.Fatal(err)
	}
	f, _ := s.FocusTasks()
	if len(f) != 1 || f[0].ID != a.ID || !f[0].IsFocus {
		t.Fatalf("focus = %+v", f)
	}
	s.SetFocus(a.ID, false)
	if f, _ = s.FocusTasks(); len(f) != 0 {
		t.Fatal("unfocus failed")
	}

	// Continuity: b opened most recently wins.
	s.Detail(a.ID)
	s.Detail(b.ID)
	last, err := s.LastOpened()
	if err != nil || last == nil || last.ID != b.ID {
		t.Fatalf("last = %v %v", last, err)
	}
	// Completed task drops out.
	s.CompleteTask(b.ID)
	last, _ = s.LastOpened()
	if last == nil || last.ID != a.ID {
		t.Fatalf("last after complete = %v", last)
	}
}

func TestQuickCaptureCreatesInbox(t *testing.T) {
	s, done := svc(t)
	defer done()
	tk, err := s.QuickCapture("remember the milk")
	if err != nil {
		t.Fatal(err)
	}
	lists, _ := s.Lists()
	found := false
	for _, l := range lists {
		if l.Name == "Inbox" && l.ID == tk.ListID {
			found = true
		}
	}
	if !found {
		t.Fatalf("inbox/list: %+v %+v", lists, tk)
	}
	// Second capture reuses the same inbox.
	tk2, _ := s.QuickCapture("another")
	if tk2.ListID != tk.ListID {
		t.Fatal("multiple inboxes created")
	}
}

func TestBreakdown(t *testing.T) {
	s, done := svc(t)
	defer done()
	l := mustList(t, s, "L")
	p := mustTask(t, s, l.ID, nil, "Prepare the spare bedroom")
	kids, err := s.Breakdown(p.ID, []string{"Remove rubbish", "  ", "Collect dirty laundry", "Vacuum floor"})
	if err != nil {
		t.Fatal(err)
	}
	if len(kids) != 3 {
		t.Fatalf("kids = %d", len(kids))
	}
	got, _ := s.TasksIn(l.ID, &p.ID)
	if len(got) != 3 || got[0].Title != "Remove rubbish" || got[2].Title != "Vacuum floor" {
		t.Fatalf("subtasks = %+v", got)
	}
}

func TestHome(t *testing.T) {
	s, done := svc(t)
	defer done()
	l := mustList(t, s, "L")
	tk := mustTask(t, s, l.ID, nil, "due thing")
	today := s.Today()
	s.UpdateTask(tk.ID, "due thing", "", &today, PriorityNormal)
	s.SetFocus(tk.ID, true)
	s.Detail(tk.ID)

	h, err := s.Home()
	if err != nil {
		t.Fatal(err)
	}
	if h.InboxID == "" || len(h.DueToday) != 1 || len(h.FocusTasks) != 1 ||
		h.LastOpened == nil || h.LastOpened.ID != tk.ID {
		t.Fatalf("home = %+v", h)
	}
}

func TestRestoreDeleted(t *testing.T) {
	s, done := svc(t)
	defer done()
	l := mustList(t, s, "L")
	p := mustTask(t, s, l.ID, nil, "p")
	mustTask(t, s, l.ID, &p.ID, "kid")

	if err := s.DeleteTask(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetTask(p.ID); err == nil {
		t.Fatal("task should be gone")
	}
	if err := s.RestoreDeleted(p.ID); err != nil {
		t.Fatal(err)
	}
	kids, _ := s.TasksIn(l.ID, &p.ID)
	if len(kids) != 1 || kids[0].Title != "kid" {
		t.Fatalf("restored kids = %+v", kids)
	}
}

func TestPostponeTask(t *testing.T) {
	s, done := svc(t)
	defer done()
	l := mustList(t, s, "L")
	tk := mustTask(t, s, l.ID, nil, "x")
	past := "2020-01-01"
	s.UpdateTask(tk.ID, "x", "", &past, PriorityNormal)

	if err := s.PostponeTask(tk.ID, 3); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTask(tk.ID)
	// Overdue → today+3
	want := time.Now().AddDate(0, 0, 3).Format("2006-01-02")
	if got.DueDate == nil || *got.DueDate != want {
		t.Fatalf("due = %v want %v", got.DueDate, want)
	}

	// Future date preserves time-of-day
	fut := "2999-01-01 18:30"
	s.UpdateTask(tk.ID, "x", "", &fut, PriorityNormal)
	s.PostponeTask(tk.ID, 1)
	got, _ = s.GetTask(tk.ID)
	if got.DueDate == nil || *got.DueDate != "2999-01-02 18:30" {
		t.Fatalf("due = %v", got.DueDate)
	}
}

func TestFocusTaskPersistence(t *testing.T) {
	s, done := svc(t)
	defer done()
	l := mustList(t, s, "L")
	tk := mustTask(t, s, l.ID, nil, "x")
	if err := s.SetFocusTaskID(tk.ID); err != nil {
		t.Fatal(err)
	}
	id, _ := s.FocusTaskID()
	if id != tk.ID {
		t.Fatalf("focus id = %q", id)
	}
	s.SetFocusTaskID("")
	id, _ = s.FocusTaskID()
	if id != "" {
		t.Fatalf("cleared focus id = %q", id)
	}
}

func TestHomeDashboardComponents(t *testing.T) {
	s, done := newSvc(t)
	defer done()

	l := mustList(t, s, "L")
	task := mustTask(t, s, l.ID, nil, "wip task")
	ms := mustMilestones(t, s)
	var wipID, doneID string
	for _, m := range ms {
		if m.IsWip {
			wipID = m.ID
		}
		if m.IsDone {
			doneID = m.ID
		}
	}
	if err := s.SetMilestone(task.ID, wipID); err != nil {
		t.Fatal(err)
	}
	_ = doneID

	h, err := s.Home()
	if err != nil {
		t.Fatal(err)
	}
	if len(h.InProgress) != 1 || h.InProgress[0].ID != task.ID {
		t.Fatalf("inProgress = %+v", h.InProgress)
	}
	if len(h.Recent) == 0 {
		t.Fatal("recent empty")
	}
	found := false
	for _, mc := range h.BoardStrip {
		if mc.ID == wipID {
			found = true
			if mc.Count != 1 {
				t.Fatalf("wip count = %d", mc.Count)
			}
		}
	}
	if !found {
		t.Fatal("boardStrip missing wip milestone")
	}
	if len(h.WeekStrip) != 7 {
		t.Fatalf("weekStrip len = %d", len(h.WeekStrip))
	}
}

func TestFocusSessionLifecycle(t *testing.T) {
	s, done := svc(t)
	defer done()
	l := mustList(t, s, "L")
	a := mustTask(t, s, l.ID, nil, "A").ID
	b := mustTask(t, s, l.ID, nil, "B").ID

	// Entering focus on a task opens a session.
	if err := s.SetFocusTaskID(a); err != nil {
		t.Fatal(err)
	}
	ss, err := s.focusSessions()
	if err != nil {
		t.Fatal(err)
	}
	if len(ss[a]) != 1 || ss[a][0].EndedAt != 0 {
		t.Fatalf("expected one open session for A, got %+v", ss[a])
	}

	// A heartbeat moves last_beat forward; re-setting the same task
	// keeps the single session running.
	first := ss[a][0]
	time.Sleep(time.Second)
	if err := s.FocusHeartbeat(); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFocusTaskID(a); err != nil {
		t.Fatal(err)
	}
	ss, _ = s.focusSessions()
	if len(ss[a]) != 1 {
		t.Fatalf("re-setting same task must not reopen, got %d sessions", len(ss[a]))
	}
	if ss[a][0].LastBeat <= first.LastBeat {
		t.Fatal("heartbeat did not advance last_beat")
	}

	// Switching tasks closes the first session and opens the next.
	if err := s.SetFocusTaskID(b); err != nil {
		t.Fatal(err)
	}
	ss, _ = s.focusSessions()
	if len(ss[a]) != 1 || ss[a][0].EndedAt == 0 {
		t.Fatal("session for A was not closed on switch")
	}
	if len(ss[b]) != 1 || ss[b][0].EndedAt != 0 {
		t.Fatal("no open session for B after switch")
	}

	// Exiting focus closes the open session.
	if err := s.SetFocusTaskID(""); err != nil {
		t.Fatal(err)
	}
	ss, _ = s.focusSessions()
	if ss[b][0].EndedAt == 0 {
		t.Fatal("session stayed open after exit")
	}
}

func TestFocusSessionHeartbeatReopens(t *testing.T) {
	s, done := svc(t)
	defer done()
	l := mustList(t, s, "L")
	a := mustTask(t, s, l.ID, nil, "A").ID
	// Simulate an upgrade state: focus task set but no session row.
	if err := s.SetSetting("focus_task_id", a); err != nil {
		t.Fatal(err)
	}
	if err := s.FocusHeartbeat(); err != nil {
		t.Fatal(err)
	}
	ss, _ := s.focusSessions()
	if len(ss[a]) != 1 || ss[a][0].EndedAt != 0 {
		t.Fatalf("heartbeat did not reopen a missing session: %+v", ss[a])
	}
}
