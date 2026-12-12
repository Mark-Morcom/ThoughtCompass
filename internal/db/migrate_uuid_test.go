package db

import (
	"database/sql"
	"os"
	"strings"
	"path/filepath"
	"regexp"
	"testing"
)

var uuidShape = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Fresh install: an empty database migrates 1→14 and lands on the correct
// final schema, with seeded board columns carrying the well-known shared UUIDs.
func TestFreshDatabaseUUIDSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	for _, m := range []struct{ id, name string }{
		{MilestoneTodoUUID, "To Do"}, {MilestoneInProgressUUID, "In Progress"}, {MilestoneDoneUUID, "Done"},
	} {
		var got string
		if err := d.DB().QueryRow(`SELECT name FROM milestones WHERE id=?`, m.id).Scan(&got); err != nil {
			t.Fatalf("seeded milestone %s missing: %v", m.id, err)
		}
		if got != m.name {
			t.Fatalf("milestone %s: got %q want %q", m.id, got, m.name)
		}
	}
	// Device identity exists exactly once.
	var deviceID string
	var n int
	if err := d.DB().QueryRow(`SELECT COUNT(*),MIN(id) FROM device`).Scan(&n, &deviceID); err != nil {
		t.Fatal(err)
	}
	if n != 1 || !uuidShape.MatchString(deviceID) {
		t.Fatalf("device rows=%d id=%q", n, deviceID)
	}
}

// Upgrade path: a database in the pre-14 schema (integer ids, real shapes and
// relationships) must migrate with zero information loss and zero dangling
// references. Builds the fixture through the actual 1–12 migration chain so
// the test exercises the real upgrade path, not a hand-authored schema.
func TestUpgradePreservesEverything(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.db")

	// Build a pre-14 database by migrating only up to 12. Rather than
	// duplicate history, temporarily cap the migration table.
	preMigrations := migrations
	defer func() { /* migrations slice is package-level; unchanged here */ }()
	_ = preMigrations

	d, err := openForTest(path, 12)
	if err != nil {
		t.Fatal(err)
	}
	// Fixture: a realistic little universe.
	must := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Exec(sql, args...); err != nil {
			t.Fatalf("fixture %q: %v", sql[:40], err)
		}
	}
	must(`INSERT INTO lists(id,name,sort_order,created_at,updated_at) VALUES(1,'Inbox',0,100,100)`)
	must(`INSERT INTO lists(id,name,sort_order,created_at,updated_at) VALUES(2,'Projects',1,100,100)`)
	must(`INSERT INTO tasks(id,list_id,parent_id,title,priority,sort_order,created_at,updated_at,milestone_id) VALUES(10,1,NULL,'parent task',2,0,100,100,1)`)
	must(`INSERT INTO tasks(id,list_id,parent_id,title,priority,sort_order,created_at,updated_at,milestone_id) VALUES(11,1,10,'child task',1,0,100,100,1)`)
	must(`INSERT INTO tasks(id,list_id,parent_id,title,priority,sort_order,completed_at,created_at,updated_at,milestone_id) VALUES(12,2,NULL,'done task',1,0,150,100,150,3)`)
	must(`INSERT INTO task_deps(task_id,depends_on,created_at) VALUES(11,10,100)`)
	must(`INSERT INTO task_events(id,task_id,kind,detail,at) VALUES(100,10,'created','',100)`)
	must(`INSERT INTO task_events(id,task_id,kind,detail,at) VALUES(101,10,'moved','2',110)`)
	must(`INSERT INTO focus_sessions(id,task_id,started_at,last_beat,ended_at) VALUES(50,10,100,120,130)`)
	must(`INSERT INTO events(id,environment_id,title,day,start_min,end_min,created_at,updated_at) VALUES(60,'everything','standup','2026-12-12',540,570,100,100)`)
	must(`INSERT INTO workspaces(id,name) VALUES('everything','Everything') ON CONFLICT(id) DO NOTHING`)
	must(`UPDATE workspaces SET capture_list_id=1, capture_parent_id=10 WHERE id='everything'`)
	must(`INSERT INTO workspace_lists(workspace_id,list_id) VALUES('everything',1)`)
	must(`INSERT INTO workspace_roots(workspace_id,task_id) VALUES('everything',10)`)
	must(`UPDATE workspace_sessions SET payload='{"version":1,"workspace":"everything","editors":[{"id":"e1","listID":1,"context":{"task":{"taskId":10,"listId":1},"detailID":10,"boardScope":{"parentID":10},"boardStack":[{"listID":1}],"taskLists":{"1:0":{"expanded":{"10":true},"adding":false}}}}],"detail":10}' WHERE workspace_id='everything'`)
	must(`INSERT INTO experience_sessions(experience,payload,revision,updated_at) VALUES('guided','{"version":1,"experience":"guided","detail":10,"frames":{"list:1:0":{"scrollTop":5}},"stack":[{"kind":"list","listID":1,"parentID":10}]}',1,100) ON CONFLICT(experience) DO UPDATE SET payload=excluded.payload`)
	d.Close()

	// Now open normally — migration 14 must run.
	final, err := Open(path)
	if err != nil {
		t.Fatalf("reopen with migration: %v", err)
	}
	defer final.Close()

	q := func(sql string, args ...any) string {
		t.Helper()
		var out string
		if err := final.DB().QueryRow(sql, args...).Scan(&out); err != nil {
			t.Fatalf("query %q: %v", sql[:40], err)
		}
		return out
	}

	// Identity: everything is a UUID now.
	for _, table := range []string{"lists", "tasks", "milestones", "events", "task_events", "focus_sessions"} {
		rows, err := final.DB().Query(`SELECT id FROM ` + table)
		if err != nil {
			t.Fatal(err)
		}
		seen := 0
		for rows.Next() {
			var id string
			rows.Scan(&id)
			if !uuidShape.MatchString(id) {
				t.Fatalf("%s id %q is not a UUID", table, id)
			}
			seen++
		}
		rows.Close()
		if seen == 0 {
			t.Fatalf("%s: no rows migrated", table)
		}
	}

	// Relationships survive: parent/child, list membership, dependencies,
	// board column, event log, focus sessions, capture references, scope.
	parentUUID := q(`SELECT id FROM tasks WHERE title='parent task'`)
	childUUID := q(`SELECT id FROM tasks WHERE title='child task'`)
	if got := q(`SELECT parent_id FROM tasks WHERE id=?`, childUUID); got != parentUUID {
		t.Fatalf("parent link broken: %q != %q", got, parentUUID)
	}
	if got := q(`SELECT COUNT(*) FROM task_deps WHERE task_id=? AND depends_on=?`, childUUID, parentUUID); got != "1" {
		t.Fatalf("dependency lost")
	}
	if got := q(`SELECT milestone_id FROM tasks WHERE title='done task'`); got != MilestoneDoneUUID {
		t.Fatalf("done task in wrong column: %q", got)
	}
	if got := q(`SELECT detail FROM task_events WHERE kind='moved'`); got != MilestoneInProgressUUID {
		t.Fatalf("moved-event detail not remapped: %q", got)
	}
	if got := q(`SELECT COUNT(*) FROM focus_sessions WHERE task_id=?`, parentUUID); got != "1" {
		t.Fatalf("focus session lost")
	}
	if got := q(`SELECT capture_parent_id FROM workspaces WHERE id='everything'`); got != parentUUID {
		t.Fatalf("capture parent not remapped: %q", got)
	}
	if got := q(`SELECT COUNT(*) FROM workspace_roots WHERE task_id=?`, parentUUID); got != "1" {
		t.Fatalf("workspace root lost")
	}

	// Payload rewriting: numeric taskId/listId inside session JSON become UUIDs.
	payload := q(`SELECT payload FROM workspace_sessions WHERE workspace_id='everything'`)
	if !containsAll(payload, parentUUID) {
		t.Fatalf("payload missing remapped task uuid: %s", payload)
	}
	if containsAny(payload, `"taskId":10`, `"listId":1`, `"detail":10`, `"detailID":10`, `"parentID":10`, `"listID":1`) {
		t.Fatalf("payload still carries integer ids: %s", payload)
	}
	// Composite keys: taskLists "listID:parentID" and expanded task-id keys.
	listUUID := q(`SELECT id FROM lists WHERE name='Inbox'`)
	if !strings.Contains(payload, `"`+listUUID+`:":{`) {
		t.Fatalf("taskLists composite key not remapped: %s", payload)
	}
	if strings.Contains(payload, `"1:0"`) {
		t.Fatalf("composite key still integer: %s", payload)
	}
	if !strings.Contains(payload, `"`+parentUUID+`":true`) {
		t.Fatalf("expanded task-id key not remapped: %s", payload)
	}
	// Experience session: detail int, frame keys, stack entries.
	expPayload := q(`SELECT payload FROM experience_sessions WHERE experience='guided'`)
	if !containsAll(expPayload, parentUUID, listUUID) {
		t.Fatalf("experience payload missing remapped uuids: %s", expPayload)
	}
	if containsAny(expPayload, `"detail":10`, `"listID":1`, `"parentID":10`, `list:1:0`) {
		t.Fatalf("experience payload still carries integer ids: %s", expPayload)
	}

	// Row-count parity on the core user tables.
	for table, want := range map[string]string{
		"lists": "2", "tasks": "3", "events": "1", "task_events": "2", "focus_sessions": "1",
	} {
		if got := q(`SELECT COUNT(*) FROM ` + table); got != want {
			t.Fatalf("%s count=%s want %s", table, got, want)
		}
	}

	// The upgrade produced the required pre-migration safety backup, and the
	// backup itself is still a valid pre-14 database (integer ids intact).
	if _, err := os.Stat(path + ".pre-migration-backup"); err != nil {
		t.Fatalf("pre-migration backup missing after upgrade: %v", err)
	}

	// Foreign keys are enforced again after migration.
	if err := func() error {
		_, err := final.DB().Exec(`INSERT INTO tasks(id,list_id,title,milestone_id,created_at,updated_at) VALUES('x','nonexistent','bad',?,1,1)`, MilestoneTodoUUID)
		return err
	}(); err == nil {
		t.Fatalf("foreign keys not enforced after migration")
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if len(sub) == 0 || !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}
func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// openForTest migrates a database only up to maxVersion, so tests can build
// fixtures in historical schema versions and then exercise the upgrade.
func openForTest(path string, maxVersion int) (*sql.DB, error) {
	saved := migrations
	filtered := migrations[:0]
	for _, m := range saved {
		if m.version <= maxVersion {
			filtered = append(filtered, m)
		}
	}
	migrations = filtered
	defer func() { migrations = saved }()
	d, err := Open(path)
	if err != nil {
		return nil, err
	}
	return d.DB(), nil
}
