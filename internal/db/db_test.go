package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupRestoreValidate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.DB().Exec(`INSERT INTO lists(name,sort_order,created_at,updated_at) VALUES('x',0,1,1)`); err != nil {
		t.Fatal(err)
	}

	bak := filepath.Join(dir, "backup.db")
	if err := d.BackupTo(bak); err != nil {
		t.Fatalf("backup: %v", err)
	}
	if err := Validate(bak); err != nil {
		t.Fatalf("validate backup: %v", err)
	}

	// Corrupt the live DB file, restore should still work? Instead, delete a row then restore.
	if _, err := d.DB().Exec(`DELETE FROM lists`); err != nil {
		t.Fatal(err)
	}
	if err := d.Restore(bak); err != nil {
		t.Fatalf("restore: %v", err)
	}
	var n int
	if err := d.DB().QueryRow(`SELECT COUNT(*) FROM lists`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("after restore: n=%d err=%v", n, err)
	}
	// Safety backup must exist.
	if !fileExists(path + ".pre-restore-backup") {
		t.Fatal("no safety backup created")
	}
	d.Close()

	// Validate rejects a non-database file.
	bad := filepath.Join(dir, "bad.db")
	os.WriteFile(bad, []byte("not sqlite"), 0o644)
	if err := Validate(bad); err == nil {
		t.Fatal("expected validation failure for garbage file")
	}
}

func createLegacyDatabase(t *testing.T, path string, version int) {
	t.Helper()
	d, err := connect(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		if m.version > version {
			break
		}
		if _, err := d.Exec(m.sql); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Exec(`INSERT INTO schema_migrations VALUES(?,?,1)`, m.version, m.name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Exec(`INSERT INTO lists(id,name,created_at,updated_at) VALUES(1,'legacy',1,1)`); err != nil {
		t.Fatal(err)
	}
}

func TestV7UpgradePreservesSessionAndTaskData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v7.db")
	createLegacyDatabase(t, path, 7)
	legacy, err := connect(path)
	if err != nil {
		t.Fatal(err)
	}
	payload := `{"version":2,"sidebar":{"visible":false,"width":240},"editors":[],"activeId":null,"closed":[]}`
	if _, err := legacy.Exec(`UPDATE workspace_sessions SET payload=?,revision=3 WHERE workspace_id='everything'`, payload); err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`INSERT INTO tasks(list_id,title,description,created_at,updated_at) VALUES(1,'Keep task','Keep notes',1,1)`); err != nil {
		t.Fatal(err)
	}
	legacy.Close()
	upgraded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	var restored, notes string
	var revision, history int
	if err := upgraded.DB().QueryRow(`SELECT payload,revision FROM workspace_sessions WHERE workspace_id='everything'`).Scan(&restored, &revision); err != nil || restored != payload || revision != 3 {
		t.Fatalf("session changed: %q %d %v", restored, revision, err)
	}
	if err := upgraded.DB().QueryRow(`SELECT description FROM tasks WHERE title='Keep task'`).Scan(&notes); err != nil || notes != "Keep notes" {
		t.Fatalf("task changed: %q %v", notes, err)
	}
	if err := upgraded.DB().QueryRow(`SELECT COUNT(*) FROM workspace_session_history`).Scan(&history); err != nil || history != 0 {
		t.Fatalf("history table: %d %v", history, err)
	}
	if !fileExists(path + ".pre-migration-backup") {
		t.Fatal("v7 upgrade did not create its safety backup")
	}
	assertListName(t, upgraded.DB(), "legacy")
}

func assertListName(t *testing.T, d *sql.DB, want string) {
	t.Helper()
	var name string
	if err := d.QueryRow(`SELECT name FROM lists ORDER BY created_at LIMIT 1`).Scan(&name); err != nil || name != want {
		t.Fatalf("list name=%q, want %q, err=%v", name, want, err)
	}
}

func TestMigrationRequiresBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.db")
	createLegacyDatabase(t, path, 1)
	if err := os.Mkdir(path+".pre-migration-backup", 0o755); err != nil {
		t.Fatal(err)
	}
	d, err := Open(path)
	if err == nil {
		d.Close()
		t.Fatal("migration proceeded without a safety backup")
	}
	raw, err := connect(path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var version int
	if err := raw.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil || version != 1 {
		t.Fatalf("schema changed without backup: version=%d err=%v", version, err)
	}
}

func TestRestoreMigratesLegacyDatabase(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "legacy.db")
	createLegacyDatabase(t, source, 1)
	d, err := Open(filepath.Join(dir, "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.Restore(source); err != nil {
		t.Fatal(err)
	}
	assertListName(t, d.DB(), "legacy")
	if _, err := d.DB().Exec(`INSERT INTO settings(key,value,updated_at) VALUES('restored','yes',1)`); err != nil {
		t.Fatalf("restored database was not migrated: %v", err)
	}
	if _, err := d.DB().Exec(`SELECT * FROM task_events`); err != nil {
		t.Fatal(err)
	}
	raw, err := connect(source)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var version int
	if err := raw.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil || version != 1 {
		t.Fatalf("restore modified source: version=%d err=%v", version, err)
	}
}

func TestRestoreMigrationFailurePreservesLiveDatabase(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "broken-legacy.db")
	createLegacyDatabase(t, source, 1)
	raw, err := connect(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE settings(conflict TEXT)`); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	d, err := Open(filepath.Join(dir, "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.DB().Exec(`INSERT INTO lists(id,name,created_at,updated_at) VALUES(1,'live',1,1)`); err != nil {
		t.Fatal(err)
	}
	if err := d.Restore(source); err == nil {
		t.Fatal("expected migration failure")
	}
	assertListName(t, d.DB(), "live")
}

func TestRestoreIncludesSourceWAL(t *testing.T) {
	dir := t.TempDir()
	source, err := Open(filepath.Join(dir, "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if _, err := source.DB().Exec(`PRAGMA wal_autocheckpoint=0; INSERT INTO lists(id,name,created_at,updated_at) VALUES(1,'in WAL',1,1)`); err != nil {
		t.Fatal(err)
	}
	d, err := Open(filepath.Join(dir, "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.Restore(source.Path()); err != nil {
		t.Fatal(err)
	}
	assertListName(t, d.DB(), "in WAL")
}

func TestFutureSchemaRejected(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "future.db")
	createLegacyDatabase(t, source, 1)
	raw, err := connect(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations VALUES(999,'future',1)`); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	if err := Validate(source); err == nil {
		t.Error("validation accepted future schema")
	}
	if d, err := Open(source); err == nil {
		d.Close()
		t.Error("open accepted future schema")
	}
	d, err := Open(filepath.Join(dir, "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.Restore(source); err == nil {
		t.Error("restore accepted future schema")
	}
	if _, err := d.DB().Exec(`SELECT * FROM settings`); err != nil {
		t.Fatalf("live connection unusable: %v", err)
	}
}

func TestRestoreRequiresSafetyBackup(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.db")
	createLegacyDatabase(t, source, 1)
	d, err := Open(filepath.Join(dir, "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.DB().Exec(`INSERT INTO lists(id,name,created_at,updated_at) VALUES(1,'live',1,1)`); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(d.Path()+".pre-restore-backup", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := d.Restore(source); err == nil {
		t.Fatal("restore proceeded without safety backup")
	}
	assertListName(t, d.DB(), "live")
}

func TestNoMigrationPreservesPreviousSafetyBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.db")
	createLegacyDatabase(t, path, 1)
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	before, err := os.ReadFile(path + ".pre-migration-backup")
	if err != nil {
		t.Fatal(err)
	}
	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	after, err := os.ReadFile(path + ".pre-migration-backup")
	if err != nil || string(after) != string(before) {
		t.Fatalf("no-op startup replaced the safety backup: %v", err)
	}
}

func TestWorkspaceUpgradePreservesV6Tasks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.db")
	createLegacyDatabase(t, path, 6)
	raw, err := connect(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO tasks(id,list_id,title,description,created_at,updated_at) VALUES(12,1,'project','private notes',1,2);
INSERT INTO tasks(id,list_id,parent_id,title,created_at,updated_at) VALUES(13,1,12,'child',1,2);
INSERT INTO task_deps(task_id,depends_on,created_at) VALUES(13,12,1)`); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var title, notes string
	if err := d.DB().QueryRow(`SELECT title,description FROM tasks WHERE title='project'`).Scan(&title, &notes); err != nil || title != "project" || notes != "private notes" {
		t.Fatalf("task changed: %q %q %v", title, notes, err)
	}
	// Relationships are expressed in the new identity: the child's parent_id
	// and the dependency must both equal the parent's migrated UUID.
	var parentUUID, childUUID string
	if err := d.DB().QueryRow(`SELECT id FROM tasks WHERE title='project'`).Scan(&parentUUID); err != nil {
		t.Fatal(err)
	}
	if err := d.DB().QueryRow(`SELECT id FROM tasks WHERE title='child'`).Scan(&childUUID); err != nil {
		t.Fatal(err)
	}
	var parent, dependency string
	if err := d.DB().QueryRow(`SELECT parent_id FROM tasks WHERE id=?`, childUUID).Scan(&parent); err != nil || parent != parentUUID {
		t.Fatalf("hierarchy changed: %q %v", parent, err)
	}
	if err := d.DB().QueryRow(`SELECT depends_on FROM task_deps WHERE task_id=?`, childUUID).Scan(&dependency); err != nil || dependency != parentUUID {
		t.Fatalf("dependency changed: %q %v", dependency, err)
	}
	var payload string
	if err := d.DB().QueryRow(`SELECT payload FROM workspace_sessions WHERE workspace_id='everything'`).Scan(&payload); err != nil || payload != "" {
		t.Fatalf("default workspace: %q %v", payload, err)
	}
	backup, err := sql.Open("sqlite", "file:"+path+".pre-migration-backup?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	var version int
	if err := backup.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil || version != 6 {
		t.Fatalf("pre-upgrade backup missing: %d %v", version, err)
	}
}

func TestMigrationIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.db")
	createLegacyDatabase(t, path, 1)
	d1, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d1.Close()
	d2, err := Open(path) // migrations must not re-run
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	if !fileExists(path + ".pre-migration-backup") {
		t.Fatal("expected pre-migration safety backup on reopen")
	}
}
