package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Migration 14 — sync-ready identity.
//
// Every synchronisable entity moves from per-database integer rowids to
// globally unique TEXT identifiers, so that records created independently on
// different devices can never collide. Foreign keys migrate to the new
// identity inside the same transaction; presentation payloads that reference
// integer ids are rewritten in place. The migration runs with foreign-key
// enforcement disabled (the runner arranges this) because old and new schemas
// coexist while rows are copied.
//
// Failure safety: the whole rebuild is one transaction — any error rolls the
// database back to the pre-migration state exactly, and the automatic
// pre-migration backup remains alongside it.

// NewUUID generates a random UUIDv4 — the canonical identity of every
// synchronisable entity, allocated at creation time on whatever device
// creates the record.
func NewUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand failure is unrecoverable; refuse to continue
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Well-known identities for the seeded board columns. Every installation —
// desktop or mobile, existing or future — must share these exact UUIDs for
// what is logically the same column, or sync would treat them as distinct.
const (
	MilestoneTodoUUID       = "00000000-0000-4000-a000-000000000001"
	MilestoneInProgressUUID = "00000000-0000-4000-a000-000000000002"
	MilestoneDoneUUID       = "00000000-0000-4000-a000-000000000003"
)

var seededMilestoneUUIDs = map[int64]string{
	1: MilestoneTodoUUID,
	2: MilestoneInProgressUUID,
	3: MilestoneDoneUUID,
}

func migrateUUIDIdentity(tx *sql.Tx) error {
	// ---- 1. Read every entity table into memory. User databases are small;
	// holding them during one transaction is deliberate and keeps the remap
	// logic simple and auditable.
	listIDs := map[int64]string{}
	taskIDs := map[int64]string{}
	milestoneIDs := map[int64]string{}
	eventIDs := map[int64]string{}
	taskEventIDs := map[int64]string{}
	focusIDs := map[int64]string{}

	readIDs := func(table string, out map[int64]string, seeded map[int64]string) error {
		rows, err := tx.Query(`SELECT id FROM ` + table)
		if err != nil {
			return fmt.Errorf("read %s: %w", table, err)
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			if seeded != nil && seeded[id] != "" {
				out[id] = seeded[id]
			} else {
				out[id] = NewUUID()
			}
		}
		return rows.Err()
	}
	if err := readIDs("lists", listIDs, nil); err != nil {
		return err
	}
	if err := readIDs("tasks", taskIDs, nil); err != nil {
		return err
	}
	if err := readIDs("milestones", milestoneIDs, seededMilestoneUUIDs); err != nil {
		return err
	}
	if err := readIDs("events", eventIDs, nil); err != nil {
		return err
	}
	if err := readIDs("task_events", taskEventIDs, nil); err != nil {
		return err
	}
	if err := readIDs("focus_sessions", focusIDs, nil); err != nil {
		return err
	}

	// ---- 2. Create the new schema alongside the old.
	const schema = `
CREATE TABLE lists_new (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    deleted_at  INTEGER
);
CREATE TABLE milestones_new (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    is_done     INTEGER NOT NULL DEFAULT 0,
    is_wip      INTEGER NOT NULL DEFAULT 0,
    is_recorded INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE tasks_new (
    id                TEXT PRIMARY KEY,
    list_id           TEXT NOT NULL REFERENCES lists(id),
    parent_id         TEXT REFERENCES tasks(id),
    title             TEXT NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    due_date          TEXT,
    priority          INTEGER NOT NULL DEFAULT 1,
    sort_order        INTEGER NOT NULL DEFAULT 0,
    completed_at      INTEGER,
    created_at        INTEGER NOT NULL,
    updated_at        INTEGER NOT NULL,
    deleted_at        INTEGER,
    is_focus          INTEGER NOT NULL DEFAULT 0,
    last_opened_at    INTEGER,
    milestone_id      TEXT NOT NULL REFERENCES milestones(id),
    start_date        TEXT,
    finish_date       TEXT,
    is_gantt_milestone INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE task_deps_new (
    task_id    TEXT NOT NULL REFERENCES tasks(id),
    depends_on TEXT NOT NULL REFERENCES tasks(id),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (task_id, depends_on)
);
CREATE TABLE task_events_new (
    id      TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES tasks(id),
    kind    TEXT NOT NULL,
    detail  TEXT NOT NULL DEFAULT '',
    at      INTEGER NOT NULL
);
CREATE TABLE focus_sessions_new (
    id         TEXT PRIMARY KEY,
    task_id    TEXT NOT NULL REFERENCES tasks(id),
    started_at INTEGER NOT NULL,
    last_beat  INTEGER NOT NULL,
    ended_at   INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE events_new (
    id             TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL,
    title          TEXT NOT NULL,
    notes          TEXT NOT NULL DEFAULT '',
    day            TEXT NOT NULL,
    end_day        TEXT,
    start_min      INTEGER,
    end_min        INTEGER,
    recurrence     TEXT NOT NULL DEFAULT '',
    until          TEXT,
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL,
    deleted_at     INTEGER
);
CREATE TABLE workspaces_new (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    scope_mode       TEXT NOT NULL DEFAULT 'all' CHECK(scope_mode IN ('all','selected')),
    sort_order       INTEGER NOT NULL DEFAULT 0,
    scope_revision   INTEGER NOT NULL DEFAULT 0,
    capture_list_id  TEXT REFERENCES lists(id),
    capture_parent_id TEXT REFERENCES tasks(id)
);
CREATE TABLE workspace_lists_new (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    list_id      TEXT NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
    PRIMARY KEY(workspace_id,list_id)
);
CREATE TABLE workspace_roots_new (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    task_id      TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    PRIMARY KEY(workspace_id,task_id)
);
CREATE TABLE device (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);`
	if _, err := tx.Exec(schema); err != nil {
		return fmt.Errorf("create new schema: %w", err)
	}

	// ---- 3. Copy rows with remapped identifiers.
	copyTable := func(insert string, scanRows string, mapRow func(rows *sql.Rows) ([]any, error)) error {
		rows, err := tx.Query(scanRows)
		if err != nil {
			return fmt.Errorf("scan: %w", err)
		}
		defer rows.Close()
		stmt, err := tx.Prepare(insert)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for rows.Next() {
			args, err := mapRow(rows)
			if err != nil {
				return err
			}
			if len(args) > 0 {
				if _, err := stmt.Exec(args...); err != nil {
					return fmt.Errorf("insert: %w", err)
				}
			}
		}
		return rows.Err()
	}
	// lists
	if err := copyTable(
		`INSERT INTO lists_new(id,name,description,sort_order,created_at,updated_at,deleted_at) VALUES(?,?,?,?,?,?,?)`,
		`SELECT id,name,description,sort_order,created_at,updated_at,deleted_at FROM lists`,
		func(rows *sql.Rows) ([]any, error) {
			var id int64
			var name, desc string
			var sortOrder, created, updated int64
			var deleted *int64
			if err := rows.Scan(&id, &name, &desc, &sortOrder, &created, &updated, &deleted); err != nil {
				return nil, err
			}
			return []any{listIDs[id], name, desc, sortOrder, created, updated, deleted}, nil
		}); err != nil {
		return fmt.Errorf("lists: %w", err)
	}

	// milestones — preserve user-created columns with fresh UUIDs, seeded
	// columns with the well-known shared identities.
	if err := copyTable(
		`INSERT INTO milestones_new(id,name,sort_order,is_done,is_wip,is_recorded) VALUES(?,?,?,?,?,?)`,
		`SELECT id,name,sort_order,is_done,is_wip,is_recorded FROM milestones`,
		func(rows *sql.Rows) ([]any, error) {
			var id int64
			var name string
			var sortOrder, isDone, isWip, isRecorded int64
			if err := rows.Scan(&id, &name, &sortOrder, &isDone, &isWip, &isRecorded); err != nil {
				return nil, err
			}
			return []any{milestoneIDs[id], name, sortOrder, isDone, isWip, isRecorded}, nil
		}); err != nil {
		return fmt.Errorf("milestones: %w", err)
	}

	// tasks
	if err := copyTable(
		`INSERT INTO tasks_new(id,list_id,parent_id,title,description,due_date,priority,sort_order,completed_at,created_at,updated_at,deleted_at,is_focus,last_opened_at,milestone_id,start_date,finish_date,is_gantt_milestone) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		`SELECT id,list_id,parent_id,title,description,due_date,priority,sort_order,completed_at,created_at,updated_at,deleted_at,is_focus,last_opened_at,milestone_id,start_date,finish_date,is_gantt_milestone FROM tasks`,
		func(rows *sql.Rows) ([]any, error) {
			var id, listID, priority, sortOrder, created, updated, isFocus, milestoneID, isGantt int64
			var parentID *int64
			var title, desc string
			var due, start, finish *string
			var completed, deleted, lastOpened *int64
			if err := rows.Scan(&id, &listID, &parentID, &title, &desc, &due, &priority, &sortOrder, &completed, &created, &updated, &deleted, &isFocus, &lastOpened, &milestoneID, &start, &finish, &isGantt); err != nil {
				return nil, err
			}
			var parent any
			if parentID != nil {
				parent = taskIDs[*parentID]
			}
			return []any{taskIDs[id], listIDs[listID], parent, title, desc, due, priority, sortOrder, completed, created, updated, deleted, isFocus, lastOpened, milestoneIDs[milestoneID], start, finish, isGantt}, nil
		}); err != nil {
		return fmt.Errorf("tasks: %w", err)
	}

	// task_deps
	if err := copyTable(
		`INSERT INTO task_deps_new(task_id,depends_on,created_at) VALUES(?,?,?)`,
		`SELECT task_id,depends_on,created_at FROM task_deps`,
		func(rows *sql.Rows) ([]any, error) {
			var taskID, dependsOn, created int64
			if err := rows.Scan(&taskID, &dependsOn, &created); err != nil {
				return nil, err
			}
			return []any{taskIDs[taskID], taskIDs[dependsOn], created}, nil
		}); err != nil {
		return fmt.Errorf("task_deps: %w", err)
	}

	// task_events — 'moved' rows carry the milestone id as text detail.
	if err := copyTable(
		`INSERT INTO task_events_new(id,task_id,kind,detail,at) VALUES(?,?,?,?,?)`,
		`SELECT id,task_id,kind,detail,at FROM task_events`,
		func(rows *sql.Rows) ([]any, error) {
			var id, taskID, at int64
			var kind, detail string
			if err := rows.Scan(&id, &taskID, &kind, &detail, &at); err != nil {
				return nil, err
			}
			if kind == "moved" && detail != "" {
				var oldMilestone int64
				if _, err := fmt.Sscanf(detail, "%d", &oldMilestone); err == nil {
					if remapped, ok := milestoneIDs[oldMilestone]; ok {
						detail = remapped
					}
				}
			}
			return []any{taskEventIDs[id], taskIDs[taskID], kind, detail, at}, nil
		}); err != nil {
		return fmt.Errorf("task_events: %w", err)
	}

	// focus_sessions
	if err := copyTable(
		`INSERT INTO focus_sessions_new(id,task_id,started_at,last_beat,ended_at) VALUES(?,?,?,?,?)`,
		`SELECT id,task_id,started_at,last_beat,ended_at FROM focus_sessions`,
		func(rows *sql.Rows) ([]any, error) {
			var id, taskID, started, beat, ended int64
			if err := rows.Scan(&id, &taskID, &started, &beat, &ended); err != nil {
				return nil, err
			}
			return []any{focusIDs[id], taskIDs[taskID], started, beat, ended}, nil
		}); err != nil {
		return fmt.Errorf("focus_sessions: %w", err)
	}

	// events
	if err := copyTable(
		`INSERT INTO events_new(id,environment_id,title,notes,day,end_day,start_min,end_min,recurrence,until,created_at,updated_at,deleted_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		`SELECT id,environment_id,title,notes,day,end_day,start_min,end_min,recurrence,until,created_at,updated_at,deleted_at FROM events`,
		func(rows *sql.Rows) ([]any, error) {
			var id int64
			var envID, title, notes, day, recurrence string
			var endDay, until *string
			var startMin, endMin, deleted *int64
			var created, updated int64
			if err := rows.Scan(&id, &envID, &title, &notes, &day, &endDay, &startMin, &endMin, &recurrence, &until, &created, &updated, &deleted); err != nil {
				return nil, err
			}
			return []any{eventIDs[id], envID, title, notes, day, endDay, startMin, endMin, recurrence, until, created, updated, deleted}, nil
		}); err != nil {
		return fmt.Errorf("events: %w", err)
	}

	// workspaces (capture references)
	if err := copyTable(
		`INSERT INTO workspaces_new(id,name,scope_mode,sort_order,scope_revision,capture_list_id,capture_parent_id) VALUES(?,?,?,?,?,?,?)`,
		`SELECT id,name,scope_mode,sort_order,scope_revision,capture_list_id,capture_parent_id FROM workspaces`,
		func(rows *sql.Rows) ([]any, error) {
			var id, name, scopeMode string
			var sortOrder, scopeRevision int64
			var captureList, captureParent *int64
			if err := rows.Scan(&id, &name, &scopeMode, &sortOrder, &scopeRevision, &captureList, &captureParent); err != nil {
				return nil, err
			}
			var cl, cp any
			if captureList != nil {
				cl = listIDs[*captureList]
			}
			if captureParent != nil {
				cp = taskIDs[*captureParent]
			}
			return []any{id, name, scopeMode, sortOrder, scopeRevision, cl, cp}, nil
		}); err != nil {
		return fmt.Errorf("workspaces: %w", err)
	}

	// workspace_lists / workspace_roots
	if err := copyTable(
		`INSERT INTO workspace_lists_new(workspace_id,list_id) VALUES(?,?)`,
		`SELECT workspace_id,list_id FROM workspace_lists`,
		func(rows *sql.Rows) ([]any, error) {
			var ws string
			var listID int64
			if err := rows.Scan(&ws, &listID); err != nil {
				return nil, err
			}
			return []any{ws, listIDs[listID]}, nil
		}); err != nil {
		return fmt.Errorf("workspace_lists: %w", err)
	}
	if err := copyTable(
		`INSERT INTO workspace_roots_new(workspace_id,task_id) VALUES(?,?)`,
		`SELECT workspace_id,task_id FROM workspace_roots`,
		func(rows *sql.Rows) ([]any, error) {
			var ws string
			var taskID int64
			if err := rows.Scan(&ws, &taskID); err != nil {
				return nil, err
			}
			return []any{ws, taskIDs[taskID]}, nil
		}); err != nil {
		return fmt.Errorf("workspace_roots: %w", err)
	}

	// ---- 4. Rewrite integer id references inside presentation payloads.
	// These are typed JSON documents; keys that carry task or list identity
	// are remapped by name wherever they appear in the structure.
	remapKeys := map[string]map[int64]string{
		"taskId": taskIDs, "parentId": taskIDs, "rootId": taskIDs,
		"captureRoot": taskIDs, "detail": taskIDs, "detailID": taskIDs,
		"parentID": taskIDs,
		"listId": listIDs, "listID": listIDs,
		"milestoneId": milestoneIDs, "milestoneID": milestoneIDs,
	}
	// Composite object keys — the frontend keys per-view state by
	// "listID:parentID" (taskLists), "kind:listID:parentID" (experience
	// frames). Integer segments that are entity ids remap; the 0 sentinel
	// becomes the empty string the string-id frontend uses.
	segIDs := map[int64]string{}
	for id, uuid := range taskIDs {
		segIDs[id] = uuid
	}
	for id, uuid := range listIDs {
		segIDs[id] = uuid
	}
	remapCompositeKey := func(key string) (string, bool) {
		parts := strings.Split(key, ":")
		changed := false
		for i, part := range parts {
			n, err := strconv.ParseInt(part, 10, 64)
			if err != nil {
				continue
			}
			if n == 0 {
				parts[i] = ""
				changed = true
				continue
			}
			if uuid, found := segIDs[n]; found {
				parts[i] = uuid
				changed = true
			}
		}
		if !changed {
			return key, false
		}
		return strings.Join(parts, ":"), true
	}
	// Object-valued keys whose own keys are task ids (expanded/collapsed
	// tree state) or composite list:parent keys.
	compositeKeyed := map[string]bool{"taskLists": true, "frames": true}
	idKeyed := map[string]bool{"expanded": true, "collapsed": true}
	remapObjectKeys := func(obj map[string]any, composite bool) bool {
		changed := false
		for k, val := range obj {
			newKey := ""
			if composite {
				if nk, ok := remapCompositeKey(k); ok {
					newKey = nk
				}
			} else if n, err := strconv.ParseInt(k, 10, 64); err == nil {
				if uuid, found := taskIDs[n]; found {
					newKey = uuid
				}
			}
			if newKey != "" && newKey != k {
				delete(obj, k)
				obj[newKey] = val
				changed = true
			}
		}
		return changed
	}
	var walk func(v any, changed *bool) any
	walk = func(v any, changed *bool) any {
		switch t := v.(type) {
		case map[string]any:
			for k, val := range t {
				if m, ok := remapKeys[k]; ok {
					if num, isNum := val.(float64); isNum {
						n := int64(num)
						if remapped, found := m[n]; found {
							t[k] = remapped
							*changed = true
							continue
						}
						// Integer sentinels and stale references must not
						// survive as numbers — the string-id frontend rejects
						// non-string id positions during session validation,
						// which would discard the whole payload. 0 is the
						// no-selection sentinel (empty string now); unknown
						// ids dangle harmlessly as their string form.
						if n == 0 {
							t[k] = ""
						} else {
							t[k] = strconv.FormatInt(n, 10)
						}
						*changed = true
						continue
					}
				}
				if (compositeKeyed[k] || idKeyed[k]) && val != nil {
					if obj, isObj := val.(map[string]any); isObj {
						if remapObjectKeys(obj, compositeKeyed[k]) {
							*changed = true
						}
					}
				}
				t[k] = walk(val, changed)
			}
			return t
		case []any:
			for i, item := range t {
				t[i] = walk(item, changed)
			}
			return t
		default:
			return v
		}
	}
	rewritePayloads := func(table, keyCol, payloadCol string) error {
		rows, err := tx.Query(`SELECT ` + keyCol + `,revision,` + payloadCol + ` FROM ` + table)
		if err != nil {
			return err
		}
		type pending struct {
			key      string
			revision int64
			payload  string
		}
		var batch []pending
		for rows.Next() {
			var p pending
			if err := rows.Scan(&p.key, &p.revision, &p.payload); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, p)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, p := range batch {
			if p.payload == "" {
				continue
			}
			var parsed any
			if err := json.Unmarshal([]byte(p.payload), &parsed); err != nil {
				continue // already malformed — not ours to repair; leave untouched
			}
			changed := false
			rewritten, err := json.Marshal(walk(parsed, &changed))
			if err != nil {
				return err
			}
			if changed {
				if _, err := tx.Exec(`UPDATE `+table+` SET `+payloadCol+`=? WHERE `+keyCol+`=? AND revision=?`, string(rewritten), p.key, p.revision); err != nil {
					return err
				}
			}
		}
		return nil
	}
	// workspace_sessions/experience_sessions are keyed without a revision
	// column in the primary table — handle them through the same walker.
	rewriteSimplePayloads := func(table, keyCol string) error {
		rows, err := tx.Query(`SELECT ` + keyCol + `,payload FROM ` + table)
		if err != nil {
			return err
		}
		type pending struct{ key, payload string }
		var batch []pending
		for rows.Next() {
			var p pending
			if err := rows.Scan(&p.key, &p.payload); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, p)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, p := range batch {
			if p.payload == "" {
				continue
			}
			var parsed any
			if err := json.Unmarshal([]byte(p.payload), &parsed); err != nil {
				continue
			}
			changed := false
			rewritten, err := json.Marshal(walk(parsed, &changed))
			if err != nil {
				return err
			}
			if changed {
				if _, err := tx.Exec(`UPDATE `+table+` SET payload=? WHERE `+keyCol+`=?`, string(rewritten), p.key); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := rewriteSimplePayloads("workspace_sessions", "workspace_id"); err != nil {
		return fmt.Errorf("workspace session payloads: %w", err)
	}
	if err := rewritePayloads("workspace_session_history", "workspace_id", "payload"); err != nil {
		return fmt.Errorf("workspace session history payloads: %w", err)
	}
	if err := rewriteSimplePayloads("experience_sessions", "experience"); err != nil {
		return fmt.Errorf("experience session payloads: %w", err)
	}
	if err := rewritePayloads("experience_session_history", "experience", "payload"); err != nil {
		return fmt.Errorf("experience session history payloads: %w", err)
	}

	// ---- 4b. Settings that carry entity identity. focus_task_id and
	// last_list reference a task/list as a stringified integer; remap them
	// like any other foreign key, and drop them if dangling — continuity of
	// attention must never point at nothing.
	for _, ref := range []struct{ key string; ids map[int64]string }{
		{"focus_task_id", taskIDs},
		{"last_list", listIDs},
	} {
		var v string
		err := tx.QueryRow(`SELECT value FROM settings WHERE key=?`, ref.key).Scan(&v)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		var oldID int64
		if _, err := fmt.Sscanf(v, "%d", &oldID); err != nil {
			continue // already non-numeric — nothing to remap
		}
		if remapped, ok := ref.ids[oldID]; ok {
			if _, err := tx.Exec(`UPDATE settings SET value=? WHERE key=?`, remapped, ref.key); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(`DELETE FROM settings WHERE key=?`, ref.key); err != nil {
				return err
			}
		}
	}

	// ---- 5. Device identity for this installation.
	if _, err := tx.Exec(`INSERT INTO device(id,name,created_at) VALUES(?,?,?)`, NewUUID(), "", time.Now().Unix()); err != nil {
		return fmt.Errorf("device identity: %w", err)
	}

	// ---- 6. Swap schemas. New tables reference final names already; the old
	// tables drop first, then the renames bring the new schema into place.
	for _, drop := range []string{
		"workspace_roots", "workspace_lists", "workspaces",
		"focus_sessions", "task_events", "task_deps", "events", "tasks", "milestones", "lists",
	} {
		if _, err := tx.Exec(`DROP TABLE ` + drop); err != nil {
			return fmt.Errorf("drop %s: %w", drop, err)
		}
	}
	for _, rename := range []string{
		"lists", "milestones", "tasks", "task_deps", "task_events",
		"focus_sessions", "events", "workspaces", "workspace_lists", "workspace_roots",
	} {
		if _, err := tx.Exec(`ALTER TABLE ` + rename + `_new RENAME TO ` + rename); err != nil {
			return fmt.Errorf("rename %s: %w", rename, err)
		}
	}

	// ---- 7. Recreate indexes on the new tables.
	const indexes = `
CREATE INDEX idx_lists_active ON lists(sort_order) WHERE deleted_at IS NULL;
CREATE INDEX idx_tasks_list   ON tasks(list_id, sort_order)  WHERE deleted_at IS NULL;
CREATE INDEX idx_tasks_parent ON tasks(parent_id, sort_order) WHERE deleted_at IS NULL;
CREATE INDEX idx_tasks_due    ON tasks(due_date) WHERE deleted_at IS NULL AND completed_at IS NULL;
CREATE INDEX idx_tasks_focus  ON tasks(is_focus) WHERE deleted_at IS NULL AND completed_at IS NULL;
CREATE INDEX idx_deps_on      ON task_deps(depends_on);
CREATE INDEX idx_events_task  ON task_events(task_id, at);
CREATE INDEX idx_focus_sessions_task ON focus_sessions(task_id, started_at);
CREATE INDEX idx_events_env   ON events(environment_id, day) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX workspaces_name_unique ON workspaces(name COLLATE NOCASE);`
	if _, err := tx.Exec(indexes); err != nil {
		return fmt.Errorf("indexes: %w", err)
	}

	return nil
}
