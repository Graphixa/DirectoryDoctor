// Package storage persists workspaces, snapshots, and review state in SQLite.
// Snapshot node rows are insert-only. Execution journal tables exist for later phases.
package storage

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Graphixa/DirectoryDoctor/internal/scanner"
	_ "modernc.org/sqlite"
)

// ponytail: one SQLite connection, WAL + a pool if concurrent writers appear.
const v1 = `
CREATE TABLE workspaces (
  id TEXT PRIMARY KEY,
  root TEXT NOT NULL UNIQUE,
  name TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE snapshots (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL REFERENCES workspaces(id),
  schema_version TEXT NOT NULL,
  root TEXT NOT NULL,
  created_at TEXT NOT NULL,
  provider TEXT NOT NULL,
  errors_json TEXT NOT NULL DEFAULT '[]'
);
CREATE TABLE nodes (
  snapshot_id TEXT NOT NULL REFERENCES snapshots(id),
  id TEXT NOT NULL,
  parent_id TEXT,
  name TEXT NOT NULL,
  kind TEXT NOT NULL,
  path TEXT NOT NULL,
  size INTEGER,
  mod_time TEXT,
  revision TEXT,
  attrs_json TEXT,
  error TEXT,
  PRIMARY KEY (snapshot_id, id)
);
CREATE TABLE plans (
  id TEXT PRIMARY KEY,
  snapshot_id TEXT NOT NULL REFERENCES snapshots(id),
  schema_version TEXT NOT NULL DEFAULT '0.1',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE operations (
  plan_id TEXT NOT NULL REFERENCES plans(id),
  id TEXT NOT NULL,
  action TEXT NOT NULL DEFAULT '',
  target_ids_json TEXT NOT NULL DEFAULT '[]',
  destination_parent_id TEXT,
  new_name TEXT,
  revision INTEGER NOT NULL DEFAULT 1,
  payload_json TEXT NOT NULL,
  PRIMARY KEY (plan_id, id)
);
CREATE TABLE operation_revisions (
  plan_id TEXT NOT NULL,
  operation_id TEXT NOT NULL,
  revision INTEGER NOT NULL,
  payload_json TEXT NOT NULL,
  created_at TEXT NOT NULL,
  PRIMARY KEY (plan_id, operation_id, revision)
);
CREATE TABLE decisions (
  plan_id TEXT NOT NULL,
  operation_id TEXT NOT NULL,
  decision TEXT NOT NULL,
  decided_at TEXT NOT NULL,
  PRIMARY KEY (plan_id, operation_id)
);
CREATE TABLE notes (
  plan_id TEXT NOT NULL,
  operation_id TEXT NOT NULL,
  body TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (plan_id, operation_id)
);
CREATE TABLE conflict_resolutions (
  plan_id TEXT NOT NULL,
  operation_id TEXT NOT NULL,
  payload_json TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (plan_id, operation_id)
);
CREATE TABLE execution_history (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  plan_id TEXT,
  operation_id TEXT,
  started_at TEXT,
  finished_at TEXT,
  status TEXT NOT NULL DEFAULT '',
  payload_json TEXT NOT NULL DEFAULT '{}'
);
CREATE TABLE recovery (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  execution_id INTEGER,
  info_json TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE TABLE preferences (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE session (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  workspace_id TEXT,
  snapshot_id TEXT,
  plan_id TEXT,
  updated_at TEXT NOT NULL
);
`

type Store struct {
	db *sql.DB
}

type Review struct {
	PlanID   string       `json:"planId,omitempty"`
	Imported bool         `json:"imported,omitempty"`
	Items    []ReviewItem `json:"items,omitempty"`
}

// ReviewItem is the frontend review row plus optional planner fields.
type ReviewItem struct {
	ID                  string            `json:"id,omitempty"`
	Index               int               `json:"i"`
	From                string            `json:"from"`
	To                  string            `json:"to"`
	Type                string            `json:"type"`
	Original            string            `json:"original,omitempty"`
	Files               []string          `json:"files,omitempty"`
	Block               bool              `json:"block,omitempty"`
	Status              string            `json:"status"`
	Note                string            `json:"note,omitempty"`
	Why                 string            `json:"why,omitempty"`
	Choices             map[string]string `json:"choices,omitempty"`
	Action              string            `json:"action,omitempty"`
	TargetIDs           []string          `json:"targetIds,omitempty"`
	DestinationParentID string            `json:"destinationParentId,omitempty"`
	NewName             string            `json:"newName,omitempty"`
	Revision            int               `json:"revision,omitempty"`
	Decision            string            `json:"decision,omitempty"`
}

type Session struct {
	WorkspaceID string
	Snapshot    *scanner.Snapshot
	Review      *Review
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{"PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL"} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, err
		}
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	var ver int
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&ver); err != nil {
		return err
	}
	if ver >= 1 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range strings.Split(v1, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("migrate v1: %w", err)
		}
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES (1, ?)`, now()); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO preferences(key, value) VALUES ('execution_enabled', 'false')`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SaveSnapshot(snap scanner.Snapshot) error {
	if snap.ID == "" {
		return fmt.Errorf("snapshot id required")
	}
	wsID := workspaceID(workspaceKey(snap))
	name := filepath.Base(snap.Root)
	if len(snap.Roots) > 1 {
		names := make([]string, len(snap.Roots))
		for i, r := range snap.Roots {
			names[i] = r.Name
		}
		name = strings.Join(names, " · ")
	}
	ts := now()
	errJSON, err := json.Marshal(snap.Errors)
	if err != nil {
		return err
	}
	if errJSON == nil {
		errJSON = []byte("[]")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO workspaces(id, root, name, created_at, updated_at) VALUES (?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET root=excluded.root, name=excluded.name, updated_at=excluded.updated_at`,
		wsID, workspaceKey(snap), name, ts, ts); err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO snapshots(id, workspace_id, schema_version, root, created_at, provider, errors_json) VALUES (?,?,?,?,?,?,?)`,
		snap.ID, wsID, snap.SchemaVersion, snap.Root, snap.Created, snap.Provider, string(errJSON))
	if err != nil {
		if !uniqueErr(err) {
			return err
		}
		// identical snapshot already stored; retarget session without touching nodes
	} else {
		ins, err := tx.Prepare(`INSERT INTO nodes(snapshot_id, id, parent_id, name, kind, path, size, mod_time, revision, attrs_json, error) VALUES (?,?,?,?,?,?,?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer ins.Close()
		for _, n := range snap.Nodes {
			attrs, err := json.Marshal(n.Attrs)
			if err != nil {
				return err
			}
			if _, err := ins.Exec(snap.ID, n.ID, nullStr(n.ParentID), n.Name, n.Kind, n.Path, n.Size, nullStr(n.ModTime), nullStr(n.Revision), string(attrs), nullStr(n.Error)); err != nil {
				return err
			}
		}
	}
	planID := "plan-" + snap.ID
	if _, err := tx.Exec(`INSERT INTO plans(id, snapshot_id, schema_version, created_at, updated_at) VALUES (?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET updated_at=excluded.updated_at`,
		planID, snap.ID, "0.1", ts, ts); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO session(id, workspace_id, snapshot_id, plan_id, updated_at) VALUES (1,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET workspace_id=excluded.workspace_id, snapshot_id=excluded.snapshot_id, plan_id=excluded.plan_id, updated_at=excluded.updated_at`,
		wsID, snap.ID, planID, ts); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO preferences(key, value) VALUES ('last_directory', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, snap.Root); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SaveReview(snapshotID string, rev Review, forcePending bool) error {
	if snapshotID == "" {
		return fmt.Errorf("snapshot id required")
	}
	if rev.PlanID == "" {
		rev.PlanID = "plan-" + snapshotID
	}
	ts := now()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO plans(id, snapshot_id, schema_version, created_at, updated_at) VALUES (?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET snapshot_id=excluded.snapshot_id, updated_at=excluded.updated_at`,
		rev.PlanID, snapshotID, "0.1", ts, ts); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM operations WHERE plan_id=?`, rev.PlanID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM decisions WHERE plan_id=?`, rev.PlanID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM notes WHERE plan_id=?`, rev.PlanID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM conflict_resolutions WHERE plan_id=?`, rev.PlanID); err != nil {
		return err
	}
	opIns, err := tx.Prepare(`INSERT INTO operations(plan_id, id, action, target_ids_json, destination_parent_id, new_name, revision, payload_json) VALUES (?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer opIns.Close()
	revIns, err := tx.Prepare(`INSERT INTO operation_revisions(plan_id, operation_id, revision, payload_json, created_at) VALUES (?,?,?,?,?) ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	defer revIns.Close()
	decIns, err := tx.Prepare(`INSERT INTO decisions(plan_id, operation_id, decision, decided_at) VALUES (?,?,?,?)`)
	if err != nil {
		return err
	}
	defer decIns.Close()
	noteIns, err := tx.Prepare(`INSERT INTO notes(plan_id, operation_id, body, updated_at) VALUES (?,?,?,?)`)
	if err != nil {
		return err
	}
	defer noteIns.Close()
	confIns, err := tx.Prepare(`INSERT INTO conflict_resolutions(plan_id, operation_id, payload_json, updated_at) VALUES (?,?,?,?)`)
	if err != nil {
		return err
	}
	defer confIns.Close()

	for i := range rev.Items {
		item := rev.Items[i]
		if item.ID == "" {
			item.ID = fmt.Sprintf("op-%d", item.Index)
		}
		if item.Revision < 1 {
			item.Revision = 1
		}
		if forcePending {
			item.Status = "Pending"
			item.Decision = "pending"
		} else {
			item.Decision = decisionOf(item.Status, item.Decision)
		}
		targets, err := json.Marshal(item.TargetIDs)
		if err != nil {
			return err
		}
		if targets == nil {
			targets = []byte("[]")
		}
		payload, err := json.Marshal(item)
		if err != nil {
			return err
		}
		action := item.Action
		if action == "" {
			action = strings.ToLower(item.Type)
		}
		if _, err := opIns.Exec(rev.PlanID, item.ID, action, string(targets), nullStr(item.DestinationParentID), nullStr(item.NewName), item.Revision, string(payload)); err != nil {
			return err
		}
		if _, err := revIns.Exec(rev.PlanID, item.ID, item.Revision, string(payload), ts); err != nil {
			return err
		}
		if _, err := decIns.Exec(rev.PlanID, item.ID, item.Decision, ts); err != nil {
			return err
		}
		if _, err := noteIns.Exec(rev.PlanID, item.ID, item.Note, ts); err != nil {
			return err
		}
		if len(item.Choices) > 0 {
			cj, err := json.Marshal(item.Choices)
			if err != nil {
				return err
			}
			if _, err := confIns.Exec(rev.PlanID, item.ID, string(cj), ts); err != nil {
				return err
			}
		}
		rev.Items[i] = item
	}
	var wsID sql.NullString
	_ = tx.QueryRow(`SELECT workspace_id FROM snapshots WHERE id=?`, snapshotID).Scan(&wsID)
	if _, err := tx.Exec(`INSERT INTO session(id, workspace_id, snapshot_id, plan_id, updated_at) VALUES (1,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET workspace_id=COALESCE(excluded.workspace_id, session.workspace_id), snapshot_id=excluded.snapshot_id, plan_id=excluded.plan_id, updated_at=excluded.updated_at`,
		wsID, snapshotID, rev.PlanID, ts); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) LoadSession() (Session, error) {
	var sess Session
	var wsID, snapID, planID sql.NullString
	err := s.db.QueryRow(`SELECT workspace_id, snapshot_id, plan_id FROM session WHERE id=1`).Scan(&wsID, &snapID, &planID)
	if err == sql.ErrNoRows {
		return sess, nil
	}
	if err != nil {
		return sess, err
	}
	sess.WorkspaceID = wsID.String
	if snapID.String != "" {
		snap, err := s.LoadSnapshot(snapID.String)
		if err != nil {
			return sess, err
		}
		sess.Snapshot = &snap
	}
	if planID.String != "" {
		rev, err := s.LoadReview(planID.String)
		if err != nil {
			return sess, err
		}
		sess.Review = &rev
	}
	return sess, nil
}

func (s *Store) LoadSnapshot(id string) (scanner.Snapshot, error) {
	var snap scanner.Snapshot
	var errJSON string
	err := s.db.QueryRow(`SELECT id, schema_version, root, created_at, provider, errors_json FROM snapshots WHERE id=?`, id).
		Scan(&snap.ID, &snap.SchemaVersion, &snap.Root, &snap.Created, &snap.Provider, &errJSON)
	if err != nil {
		return snap, err
	}
	if errJSON != "" && errJSON != "null" {
		_ = json.Unmarshal([]byte(errJSON), &snap.Errors)
	}
	rows, err := s.db.Query(`SELECT id, parent_id, name, kind, path, size, mod_time, revision, attrs_json, error FROM nodes WHERE snapshot_id=?`, id)
	if err != nil {
		return snap, err
	}
	defer rows.Close()
	for rows.Next() {
		var n scanner.Node
		var parent, mod, rev, attrs, nodeErr sql.NullString
		var size sql.NullInt64
		if err := rows.Scan(&n.ID, &parent, &n.Name, &n.Kind, &n.Path, &size, &mod, &rev, &attrs, &nodeErr); err != nil {
			return snap, err
		}
		n.ParentID = parent.String
		n.ModTime = mod.String
		n.Revision = rev.String
		n.Error = nodeErr.String
		if size.Valid {
			n.Size = size.Int64
		}
		if attrs.String != "" && attrs.String != "null" {
			_ = json.Unmarshal([]byte(attrs.String), &n.Attrs)
		}
		snap.Nodes = append(snap.Nodes, n)
	}
	if err := rows.Err(); err != nil {
		return snap, err
	}
	scanner.RestoreRoots(&snap)
	return snap, nil
}

func (s *Store) Pref(key string) string {
	var v string
	_ = s.db.QueryRow(`SELECT value FROM preferences WHERE key=?`, key).Scan(&v)
	return v
}

func (s *Store) LoadReview(planID string) (Review, error) {
	rev := Review{PlanID: planID}
	rows, err := s.db.Query(`SELECT payload_json FROM operations WHERE plan_id=?`, planID)
	if err != nil {
		return rev, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return rev, err
		}
		var item ReviewItem
		if err := json.Unmarshal([]byte(raw), &item); err != nil {
			return rev, err
		}
		rev.Items = append(rev.Items, item)
	}
	if err := rows.Err(); err != nil {
		return rev, err
	}
	sort.Slice(rev.Items, func(i, j int) bool { return rev.Items[i].Index < rev.Items[j].Index })
	if len(rev.Items) > 0 {
		rev.Imported = true
	}
	if err := s.overlayDecisions(&rev); err != nil {
		return rev, err
	}
	return rev, nil
}

func (s *Store) overlayDecisions(rev *Review) error {
	rows, err := s.db.Query(`SELECT operation_id, decision FROM decisions WHERE plan_id=?`, rev.PlanID)
	if err != nil {
		return err
	}
	defer rows.Close()
	dec := map[string]string{}
	for rows.Next() {
		var id, d string
		if err := rows.Scan(&id, &d); err != nil {
			return err
		}
		dec[id] = d
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range rev.Items {
		d, ok := dec[rev.Items[i].ID]
		if !ok {
			continue
		}
		rev.Items[i].Decision = d
		rev.Items[i].Status = statusOfDecision(d)
	}
	return nil
}

func statusOfDecision(d string) string {
	switch d {
	case "approved":
		return "Approved"
	case "rejected":
		return "Excluded"
	case "changes_requested":
		return "Revision"
	default:
		return "Pending"
	}
}

const (
	recoveryDryRun = "No files were changed. Dry-run steps cannot be rolled back because nothing moved."
	recoveryLocked = "Live execution is locked. Recovery for real filesystem changes is not available."
)

type HistoryRow struct {
	PlanID      string          `json:"planId,omitempty"`
	OperationID string          `json:"operationId,omitempty"`
	Status      string          `json:"status"`
	StartedAt   string          `json:"startedAt,omitempty"`
	FinishedAt  string          `json:"finishedAt,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
}

type AuditEvent struct {
	Kind        string          `json:"kind"`
	OperationID string          `json:"operationId,omitempty"`
	At          string          `json:"at,omitempty"`
	Action      string          `json:"action,omitempty"`
	Status      string          `json:"status,omitempty"`
	Decision    string          `json:"decision,omitempty"`
	From        string          `json:"from,omitempty"`
	To          string          `json:"to,omitempty"`
	Note        string          `json:"note,omitempty"`
	Message     string          `json:"message,omitempty"`
	DryRun      bool            `json:"dryRun,omitempty"`
	Recoverable bool            `json:"recoverable"`
	Choices     json.RawMessage `json:"choices,omitempty"`
}

type Audit struct {
	Format           string       `json:"format"`
	SchemaVersion    string       `json:"schemaVersion"`
	GeneratedAt      string       `json:"generatedAt,omitempty"`
	PlanID           string       `json:"planId,omitempty"`
	SnapshotID       string       `json:"snapshotId,omitempty"`
	DryRun           bool         `json:"dryRun"`
	ExecutionEnabled bool         `json:"executionEnabled"`
	Recoverable      bool         `json:"recoverable"`
	Recovery         string       `json:"recovery"`
	Events           []AuditEvent `json:"events"`
}

func (s *Store) AppendHistory(rows []HistoryRow) error {
	if s == nil || len(rows) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO execution_history(plan_id, operation_id, started_at, finished_at, status, payload_json) VALUES (?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	ts := now()
	for _, row := range rows {
		payload := row.Payload
		if len(payload) == 0 {
			payload = []byte("{}")
		}
		if _, err := stmt.Exec(nullStr(row.PlanID), nullStr(row.OperationID), ts, ts, row.Status, string(payload)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListHistory(planID string) ([]HistoryRow, error) {
	rows, err := s.db.Query(`SELECT plan_id, operation_id, status, COALESCE(started_at,''), COALESCE(finished_at,''), payload_json FROM execution_history WHERE plan_id=? ORDER BY id`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryRow{}
	for rows.Next() {
		var row HistoryRow
		var plan, op, payload sql.NullString
		if err := rows.Scan(&plan, &op, &row.Status, &row.StartedAt, &row.FinishedAt, &payload); err != nil {
			return nil, err
		}
		row.PlanID, row.OperationID = plan.String, op.String
		if payload.String != "" {
			row.Payload = json.RawMessage(payload.String)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) LoadAudit(planID string) (Audit, error) {
	out := Audit{
		Format:        "DirectoryDoctor execution report",
		SchemaVersion: "0.1",
		PlanID:        planID,
		Recoverable:   false,
		Recovery:      recoveryLocked,
		Events:        []AuditEvent{},
	}
	if s == nil || planID == "" {
		return out, nil
	}
	decRows, err := s.db.Query(`SELECT d.operation_id, d.decision, d.decided_at, COALESCE(o.payload_json,'') FROM decisions d LEFT JOIN operations o ON o.plan_id=d.plan_id AND o.id=d.operation_id WHERE d.plan_id=?`, planID)
	if err := eachRow(decRows, err, func(rows *sql.Rows) error {
		var id, decision, at, payload string
		if err := rows.Scan(&id, &decision, &at, &payload); err != nil {
			return err
		}
		from, to, action := pathsOf(payload)
		out.Events = append(out.Events, AuditEvent{
			Kind: "decision", OperationID: id, At: at, Action: action, Status: statusOfDecision(decision),
			Decision: decision, From: from, To: to, Recoverable: false,
		})
		return nil
	}); err != nil {
		return out, err
	}
	noteRows, err := s.db.Query(`SELECT n.operation_id, n.body, n.updated_at, COALESCE(o.payload_json,'') FROM notes n LEFT JOIN operations o ON o.plan_id=n.plan_id AND o.id=n.operation_id WHERE n.plan_id=? AND TRIM(n.body)<>''`, planID)
	if err := eachRow(noteRows, err, func(rows *sql.Rows) error {
		var id, body, at, payload string
		if err := rows.Scan(&id, &body, &at, &payload); err != nil {
			return err
		}
		from, to, _ := pathsOf(payload)
		out.Events = append(out.Events, AuditEvent{
			Kind: "note", OperationID: id, At: at, From: from, To: to, Note: body, Recoverable: false,
		})
		return nil
	}); err != nil {
		return out, err
	}
	confRows, err := s.db.Query(`SELECT c.operation_id, c.payload_json, c.updated_at, COALESCE(o.payload_json,'') FROM conflict_resolutions c LEFT JOIN operations o ON o.plan_id=c.plan_id AND o.id=c.operation_id WHERE c.plan_id=?`, planID)
	if err := eachRow(confRows, err, func(rows *sql.Rows) error {
		var id, choices, at, payload string
		if err := rows.Scan(&id, &choices, &at, &payload); err != nil {
			return err
		}
		from, to, _ := pathsOf(payload)
		ev := AuditEvent{Kind: "conflict", OperationID: id, At: at, From: from, To: to, Recoverable: false, Message: "resolved"}
		if choices != "" {
			ev.Choices = json.RawMessage(choices)
			ev.Message = choiceSummary(choices)
		}
		out.Events = append(out.Events, ev)
		return nil
	}); err != nil {
		return out, err
	}
	hist, err := s.ListHistory(planID)
	if err != nil {
		return out, err
	}
	for _, row := range hist {
		ev := AuditEvent{Kind: "journal", OperationID: row.OperationID, Status: row.Status, At: row.FinishedAt, DryRun: true, Recoverable: false}
		if ev.At == "" {
			ev.At = row.StartedAt
		}
		var st struct {
			Action    string `json:"action"`
			Original  string `json:"original"`
			Resulting string `json:"resulting"`
			Message   string `json:"message"`
			Status    string `json:"status"`
		}
		if len(row.Payload) > 0 {
			_ = json.Unmarshal(row.Payload, &st)
		}
		if st.Status != "" {
			ev.Status = st.Status
		}
		ev.Action, ev.From, ev.To, ev.Message = st.Action, st.Original, st.Resulting, st.Message
		out.Events = append(out.Events, ev)
		out.DryRun = true
		out.Recovery = recoveryDryRun
	}
	sort.SliceStable(out.Events, func(i, j int) bool { return out.Events[i].At > out.Events[j].At })
	return out, nil
}

func eachRow(rows *sql.Rows, err error, fn func(*sql.Rows) error) error {
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func pathsOf(raw string) (from, to, action string) {
	var item struct {
		From   string `json:"from"`
		To     string `json:"to"`
		Action string `json:"action"`
		Type   string `json:"type"`
	}
	_ = json.Unmarshal([]byte(raw), &item)
	action = item.Action
	if action == "" {
		action = strings.ToLower(item.Type)
	}
	return item.From, item.To, action
}

func choiceSummary(raw string) string {
	var choices map[string]string
	if json.Unmarshal([]byte(raw), &choices) != nil || len(choices) == 0 {
		return "resolved"
	}
	seen := map[string]bool{}
	parts := make([]string, 0, len(choices))
	for _, v := range choices {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		parts = append(parts, v)
	}
	sort.Strings(parts)
	if len(parts) == 0 {
		return "resolved"
	}
	return strings.Join(parts, ", ")
}

func workspaceKey(snap scanner.Snapshot) string {
	if len(snap.Roots) < 2 {
		return snap.Root
	}
	keys := make([]string, len(snap.Roots))
	for i, r := range snap.Roots {
		keys[i] = strings.ToLower(filepath.Clean(r.Path))
	}
	sort.Strings(keys)
	return strings.Join(keys, "\n")
}

func workspaceID(root string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(root))))
	return "ws-" + hex.EncodeToString(sum[:16])
}

func decisionOf(status, decision string) string {
	if decision == "pending" || decision == "approved" || decision == "rejected" || decision == "changes_requested" {
		if status == "" || status == "Pending" {
			return decision
		}
	}
	switch status {
	case "Approved":
		return "approved"
	case "Excluded":
		return "rejected"
	case "Revision":
		return "changes_requested"
	default:
		return "pending"
	}
}

func uniqueErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}
