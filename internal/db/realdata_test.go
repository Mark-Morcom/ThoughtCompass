package db

import (
	"os"
	"path/filepath"
	"testing"
)

// Real-data upgrade verification: copies an actual user database snapshot
// (integer-id era) into a temp dir, migrates it, and sweeps for information
// loss and dangling references. Skips unless REALDB points at a snapshot —
// the fixture is personal data and must never enter the repository.
func TestRealDatabaseUpgrade(t *testing.T) {
	src := os.Getenv("REALDB")
	if src == "" {
		t.Skip("set REALDB to a pre-14 database snapshot to run real-data verification")
	}
	content, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.db")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Open(path)
	if err != nil {
		t.Fatalf("migration of real database failed: %v", err)
	}
	defer d.Close()

	counts := map[string]int{}
	total := 0
	for _, table := range []string{"tasks", "lists", "events", "task_events", "focus_sessions", "milestones"} {
		var n int
		if err := d.DB().QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		counts[table] = n
		total += n
	}
	t.Logf("migrated row counts: %v", counts)
	if counts["tasks"] == 0 {
		t.Fatalf("real database migrated with zero tasks — information loss")
	}

	dangling := 0
	for _, c := range []string{
		`SELECT COUNT(*) FROM tasks t LEFT JOIN lists l ON t.list_id=l.id WHERE l.id IS NULL`,
		`SELECT COUNT(*) FROM tasks t LEFT JOIN tasks p ON t.parent_id=p.id WHERE t.parent_id IS NOT NULL AND p.id IS NULL`,
		`SELECT COUNT(*) FROM tasks t LEFT JOIN milestones m ON t.milestone_id=m.id WHERE m.id IS NULL`,
		`SELECT COUNT(*) FROM task_deps dd LEFT JOIN tasks t ON dd.task_id=t.id WHERE t.id IS NULL`,
		`SELECT COUNT(*) FROM task_events e LEFT JOIN tasks t ON e.task_id=t.id WHERE t.id IS NULL`,
		`SELECT COUNT(*) FROM focus_sessions f LEFT JOIN tasks t ON f.task_id=t.id WHERE t.id IS NULL`,
		`SELECT COUNT(*) FROM workspace_roots r LEFT JOIN tasks t ON r.task_id=t.id WHERE t.id IS NULL`,
		`SELECT COUNT(*) FROM workspace_lists wl LEFT JOIN lists l ON wl.list_id=l.id WHERE l.id IS NULL`,
	} {
		var n int
		if err := d.DB().QueryRow(c).Scan(&n); err != nil {
			t.Fatalf("integrity query: %v", err)
		}
		dangling += n
	}
	if dangling != 0 {
		t.Fatalf("%d dangling references after migration", dangling)
	}

	if _, err := os.Stat(path + ".pre-migration-backup"); err != nil {
		t.Fatalf("pre-migration backup missing: %v", err)
	}
}
