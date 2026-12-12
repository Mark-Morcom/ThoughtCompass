package tasks

import (
	"errors"
	"testing"
)

func mustMilestones(t *testing.T, s *Service) []Milestone {
	t.Helper()
	ms, err := s.Milestones()
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

func TestMilestoneDefaultsAndBackfill(t *testing.T) {
	s, done := newSvc(t)
	defer done()

	ms := mustMilestones(t, s)
	if len(ms) != 3 || !ms[2].IsDone || !ms[1].IsWip {
		t.Fatalf("default milestones wrong: %+v", ms)
	}

	l := mustList(t, s, "L")
	tk := mustTask(t, s, l.ID, nil, "done already")
	if err := s.CompleteTask(tk.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTask(tk.ID)
	if got.MilestoneID != ms[2].ID {
		t.Fatalf("completed task not on Done milestone: %+v", got)
	}
}

func TestSetMilestoneDoneUsesCompletionEngine(t *testing.T) {
	s, done := newSvc(t)
	defer done()

	ms := mustMilestones(t, s)
	doneID := ms[2].ID
	l := mustList(t, s, "L")

	// Parent with open child cannot move to Done.
	p := mustTask(t, s, l.ID, nil, "parent")
	c := mustTask(t, s, l.ID, ptr(p.ID), "child")
	if err := s.SetMilestone(p.ID, doneID); !errors.Is(err, ErrHasOpenChildren) {
		t.Fatalf("expected ErrHasOpenChildren, got %v", err)
	}
	if err := s.CompleteTask(c.ID); err != nil {
		t.Fatal(err)
	}
	// Completing the child cascades: parent lands on Done too.
	got, _ := s.GetTask(p.ID)
	if got.MilestoneID != doneID || got.CompletedAt == nil {
		t.Fatalf("cascade milestone wrong: %+v", got)
	}
}

func TestSetMilestoneRoundTrip(t *testing.T) {
	s, done := newSvc(t)
	defer done()

	ms := mustMilestones(t, s)
	l := mustList(t, s, "L")
	tk := mustTask(t, s, l.ID, nil, "task")

	if err := s.SetMilestone(tk.ID, ms[1].ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTask(tk.ID)
	if got.MilestoneID != ms[1].ID || got.CompletedAt != nil {
		t.Fatalf("in progress wrong: %+v", got)
	}
	if err := s.SetMilestone(tk.ID, ms[2].ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetTask(tk.ID)
	if got.CompletedAt == nil {
		t.Fatal("dragging to Done must complete the task")
	}
	// Drag back out of Done → reopened and back on the board column.
	if err := s.SetMilestone(tk.ID, ms[0].ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetTask(tk.ID)
	if got.CompletedAt != nil || got.MilestoneID != ms[0].ID {
		t.Fatalf("reopen via board wrong: %+v", got)
	}
}

func TestReopenResetsMilestone(t *testing.T) {
	s, done := newSvc(t)
	defer done()

	ms := mustMilestones(t, s)
	l := mustList(t, s, "L")
	tk := mustTask(t, s, l.ID, nil, "task")
	if err := s.CompleteTask(tk.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.ReopenTask(tk.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTask(tk.ID)
	if got.MilestoneID != ms[0].ID {
		t.Fatalf("reopened task should return to first milestone: %+v", got)
	}
}

func TestBoardScopes(t *testing.T) {
	s, done := newSvc(t)
	defer done()

	l1 := mustList(t, s, "L1")
	l2 := mustList(t, s, "L2")
	a := mustTask(t, s, l1.ID, nil, "a")
	b := mustTask(t, s, l2.ID, nil, "b")
	mustTask(t, s, l1.ID, ptr(a.ID), "a-child")

	combined, err := s.Board(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	for _, m := range combined {
		n += len(m.Tasks)
	}
	if n != 2 {
		t.Fatalf("combined board should show 2 root tasks, got %d", n)
	}

	lb, err := s.Board(&l1.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	n = 0
	for _, m := range lb {
		n += len(m.Tasks)
	}
	if n != 1 || lb[0].Tasks[0].ID != a.ID {
		t.Fatalf("list board wrong: %+v", lb)
	}

	pb, err := s.Board(nil, &a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pb[0].Tasks) != 1 || pb[0].Tasks[0].ListID != l1.ID {
		t.Fatalf("parent board wrong: %+v", pb)
	}
	_ = b
}

func TestMilestoneCRUDAndMerge(t *testing.T) {
	s, done := newSvc(t)
	defer done()

	l := mustList(t, s, "L")
	tk := mustTask(t, s, l.ID, nil, "task")
	seed := mustMilestones(t, s)
	if err := s.SetMilestone(tk.ID, seed[1].ID); err != nil {
		t.Fatal(err)
	}

	m, err := s.CreateMilestone("Waiting", false)
	if err != nil {
		t.Fatal(err)
	}
	if m.SortOrder != 3 {
		t.Fatalf("new milestone sort_order=%d", m.SortOrder)
	}
	if err := s.RenameMilestone(m.ID, "Waiting for someone"); err != nil {
		t.Fatal(err)
	}
	if err := s.ReorderMilestones([]string{seed[0].ID, seed[1].ID, m.ID, seed[2].ID}); err != nil {
		t.Fatal(err)
	}

	// Delete "In Progress" — task merges into first remaining column.
	if err := s.DeleteMilestone(seed[1].ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTask(tk.ID)
	if got.MilestoneID != seed[0].ID {
		t.Fatalf("merge failed: milestone %s", got.MilestoneID)
	}
	// wip flag should have moved to the merge target.
	ms := mustMilestones(t, s)
	if !ms[0].IsWip {
		t.Fatalf("wip flag lost on merge: %+v", ms)
	}
	// Done and the custom column can go — completed tasks keep completed_at.
	if err := s.DeleteMilestone(seed[2].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteMilestone(m.ID); err != nil {
		t.Fatal(err)
	}
	// One column left: it cannot be deleted.
	if err := s.DeleteMilestone(seed[0].ID); err == nil {
		t.Fatal("expected error deleting last milestone")
	}
}

func TestMilestonePropagatesToParents(t *testing.T) {
	s, done := newSvc(t)
	defer done()

	ms := mustMilestones(t, s)
	l := mustList(t, s, "L")
	p := mustTask(t, s, l.ID, nil, "parent")
	c1 := mustTask(t, s, l.ID, ptr(p.ID), "child 1")
	c2 := mustTask(t, s, l.ID, ptr(p.ID), "child 2")

	if err := s.SetMilestone(c1.ID, ms[1].ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTask(p.ID)
	if got.MilestoneID != ms[1].ID {
		t.Fatalf("parent should show In Progress, got milestone %q", got.MilestoneID)
	}
	// Child moved back to To Do while sibling still there → parent To Do.
	if err := s.SetMilestone(c1.ID, ms[0].ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetTask(p.ID)
	if got.MilestoneID != ms[0].ID {
		t.Fatalf("parent should fall back to To Do, got %q", got.MilestoneID)
	}
	// Deleting the in-progress child lowers the parent again.
	if err := s.SetMilestone(c2.ID, ms[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTask(c2.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetTask(p.ID)
	if got.MilestoneID != ms[0].ID {
		t.Fatalf("parent should return to To Do after child delete, got %q", got.MilestoneID)
	}
}

func TestWIPCount(t *testing.T) {
	s, done := newSvc(t)
	defer done()

	l := mustList(t, s, "L")
	mustTask(t, s, l.ID, nil, "todo")
	inProg := mustTask(t, s, l.ID, nil, "doing")
	wipMs := mustMilestones(t, s)
	if err := s.SetMilestone(inProg.ID, wipMs[1].ID); err != nil {
		t.Fatal(err)
	}
	n, err := s.WIPCount()
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("wip count = %d", n)
	}
}
