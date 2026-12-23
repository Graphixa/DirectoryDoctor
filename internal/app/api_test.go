package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Graphixa/DirectoryDoctor/internal/config"
	"github.com/Graphixa/DirectoryDoctor/internal/scanner"
)

func isolateConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	config.UseMemoryVault()
}

func assertConfigJSONHidesKey(t *testing.T, secret string) {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), secret) || strings.Contains(string(b), "llmAPIKey") {
		t.Fatalf("config.json has key material: %s", b)
	}
}

func newAPI(t *testing.T, pick func() ([]string, error)) *API {
	t.Helper()
	api := New(nil, pick)
	t.Cleanup(api.Close)
	return api
}

func waitSnapshot(t *testing.T, base string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res, err := http.Get(base + "/api/snapshot")
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode == http.StatusOK {
			return readJSON(t, res)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for snapshot")
	return nil
}

func TestScanLifecycle(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	api := newAPI(t, func() ([]string, error) { return []string{root}, nil })
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)

	res, err := http.Get(srv.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	body := readJSON(t, res)
	if body["native"] != true || body["executionEnabled"] != false {
		t.Fatalf("status: %v", body)
	}

	res, err = http.Post(srv.URL+"/api/directory", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	picked := readJSON(t, res)
	paths, _ := picked["paths"].([]any)
	if picked["path"] != root || len(paths) != 1 || paths[0] != root {
		t.Fatalf("pick: %v", picked)
	}

	res, err = http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{"path":`+jsonString(root)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()

	snap := waitSnapshot(t, srv.URL)
	if snap["id"] == nil || snap["root"] != root {
		t.Fatalf("snapshot: %v", snap)
	}
	nodes, _ := snap["nodes"].([]any)
	if len(nodes) < 2 {
		t.Fatalf("nodes: %v", nodes)
	}
}

func TestResumeSession(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	api1 := newAPI(t, nil)
	srv1 := httptest.NewServer(api1.Handler())
	res, err := http.Post(srv1.URL+"/api/scan", "application/json", strings.NewReader(`{"path":`+jsonString(root)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()
	snap := waitSnapshot(t, srv1.URL)
	file := firstFile(t, snap)
	from := file["path"].(string)
	to := strings.TrimSuffix(from, file["name"].(string)) + "b.txt"
	body := `{"imported":true,"items":[{"id":"op1","i":0,"from":` + jsonString(from) + `,"to":` + jsonString(to) + `,"type":"Rename","status":"Approved","note":"clearer name"}]}`
	res, err = http.Post(srv1.URL+"/api/plan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	saved := readJSON(t, res)
	if saved["planId"] == nil {
		t.Fatalf("plan: %v", saved)
	}
	srv1.Close()
	api1.Close()

	api2 := newAPI(t, nil)
	srv2 := httptest.NewServer(api2.Handler())
	t.Cleanup(srv2.Close)
	res, err = http.Get(srv2.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	st := readJSON(t, res)
	if st["snapshotId"] != snap["id"] || st["root"] != root {
		t.Fatalf("status resume: %v", st)
	}
	res, err = http.Get(srv2.URL + "/api/snapshot")
	if err != nil {
		t.Fatal(err)
	}
	again := readJSON(t, res)
	if again["id"] != snap["id"] {
		t.Fatalf("snapshot resume: %v", again)
	}
	review, _ := again["review"].(map[string]any)
	items, _ := review["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("review: %v", again["review"])
	}
	item := items[0].(map[string]any)
	if item["status"] != "Pending" || item["note"] != "clearer name" {
		t.Fatalf("imported decision must resume pending: %v", item)
	}
}

func TestDecisionRoundTrip(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	api1 := newAPI(t, nil)
	srv1 := httptest.NewServer(api1.Handler())
	res, err := http.Post(srv1.URL+"/api/scan", "application/json", strings.NewReader(`{"path":`+jsonString(root)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()
	waitSnapshot(t, srv1.URL)
	body := `{"imported":false,"items":[{"id":"op1","i":0,"from":"a.txt","to":"b.txt","type":"Rename","status":"Approved","note":"keep this","revision":1}]}`
	res, err = http.Post(srv1.URL+"/api/plan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	saved := readJSON(t, res)
	if reviewItem(t, saved, 0)["status"] != "Approved" {
		t.Fatalf("decision save: %v", saved)
	}
	srv1.Close()
	api1.Close()

	api2 := newAPI(t, nil)
	srv2 := httptest.NewServer(api2.Handler())
	t.Cleanup(srv2.Close)
	res, err = http.Get(srv2.URL + "/api/snapshot")
	if err != nil {
		t.Fatal(err)
	}
	again := readJSON(t, res)
	review, _ := again["review"].(map[string]any)
	item := reviewItem(t, review, 0)
	if item["status"] != "Approved" || item["note"] != "keep this" || item["to"] != "b.txt" {
		t.Fatalf("decision resume: %v", review)
	}

	body = `{"imported":false,"items":[{"id":"op1","i":0,"from":"a.txt","to":"c.txt","type":"Rename","status":"Approved","note":"keep this","revision":1}]}`
	res, err = http.Post(srv2.URL+"/api/plan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	revised := readJSON(t, res)
	item = reviewItem(t, revised, 0)
	if item["status"] != "Pending" {
		t.Fatalf("edit must revoke approval: %v", item)
	}
	rev, _ := item["revision"].(float64)
	if rev < 2 {
		t.Fatalf("revision: %v", item)
	}
}

func reviewItem(t *testing.T, obj map[string]any, i int) map[string]any {
	t.Helper()
	items, _ := obj["items"].([]any)
	if i >= len(items) {
		t.Fatalf("items: %v", obj)
	}
	item, _ := items[i].(map[string]any)
	return item
}

func TestProposedTreeOnPlan(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	api := newAPI(t, nil)
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	res, err := http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{"path":`+jsonString(root)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()
	snap := waitSnapshot(t, srv.URL)
	file := firstFile(t, snap)
	from := file["path"].(string)
	to := strings.TrimSuffix(from, file["name"].(string)) + "b.txt"
	body := `{"imported":false,"items":[{"id":"op1","i":0,"from":` + jsonString(from) + `,"to":` + jsonString(to) + `,"type":"Rename","status":"Pending","revision":1}]}`
	res, err = http.Post(srv.URL+"/api/plan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	saved := readJSON(t, res)
	got := findProposed(t, saved["proposed"], file["id"].(string))
	if got["name"] != "b.txt" || got["path"] != to {
		t.Fatalf("proposed rename: %v", got)
	}
	res, err = http.Get(srv.URL + "/api/snapshot")
	if err != nil {
		t.Fatal(err)
	}
	again := readJSON(t, res)
	got = findProposed(t, again["proposed"], file["id"].(string))
	if got["name"] != "b.txt" {
		t.Fatalf("snapshot proposed: %v", again["proposed"])
	}
	res, err = http.Get(srv.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	st := readJSON(t, res)
	if st["executionEnabled"] != false {
		t.Fatalf("execution must stay off: %v", st)
	}
}

func TestImportPlanRejectsAndStripsApproval(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	api := newAPI(t, nil)
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	res, err := http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{"path":`+jsonString(root)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()
	snap := waitSnapshot(t, srv.URL)
	file := firstFile(t, snap)

	bad := map[string]any{
		"schemaVersion": "0.1", "id": "p1", "snapshotId": "wrong",
		"operations": []any{map[string]any{"id": "op1", "revision": 1, "action": "rename", "targetIds": []string{file["id"].(string)}, "newName": "b.txt", "decision": "approved"}},
	}
	raw, _ := json.Marshal(bad)
	res, err = http.Post(srv.URL+"/api/plan", "application/json", strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusBadRequest {
		t.Fatal(res.Status, readJSON(t, res))
	}
	rejected := readJSON(t, res)
	findings, _ := rejected["findings"].([]any)
	if len(findings) == 0 {
		t.Fatalf("expected findings: %v", rejected)
	}
	if code, _ := findings[0].(map[string]any)["code"].(string); code != "snapshot_mismatch" {
		t.Fatalf("findings: %v", findings)
	}

	preview := map[string]any{"preview": true, "imported": true, "plan": map[string]any{
		"schemaVersion": "0.1", "id": "p1", "snapshotId": snap["id"],
		"operations": []any{map[string]any{"id": "op1", "revision": 1, "action": "rename", "targetIds": []string{file["id"].(string)}, "newName": "b.txt", "decision": "approved"}},
	}}
	raw, _ = json.Marshal(preview)
	res, err = http.Post(srv.URL+"/api/plan", "application/json", strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	shown := readJSON(t, res)
	if shown["ok"] != true {
		t.Fatalf("preview: %v", shown)
	}
	if reviewItem(t, shown, 0)["status"] != "Pending" {
		t.Fatalf("preview must strip approval: %v", shown)
	}
	res, err = http.Get(srv.URL + "/api/snapshot")
	if err != nil {
		t.Fatal(err)
	}
	still := readJSON(t, res)
	if _, ok := still["review"]; ok {
		t.Fatalf("preview must not persist: %v", still["review"])
	}

	raw, _ = json.Marshal(preview["plan"])
	res, err = http.Post(srv.URL+"/api/plan", "application/json", strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	saved := readJSON(t, res)
	if reviewItem(t, saved, 0)["status"] != "Pending" {
		t.Fatalf("imported approval stored: %v", saved)
	}
	res, err = http.Get(srv.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	st := readJSON(t, res)
	if st["executionEnabled"] != false {
		t.Fatalf("execution must stay off: %v", st)
	}
}

func firstFile(t *testing.T, snap map[string]any) map[string]any {
	t.Helper()
	nodes, _ := snap["nodes"].([]any)
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		if n["kind"] == "file" {
			return n
		}
	}
	t.Fatalf("no file in snapshot: %v", snap["nodes"])
	return nil
}

func findProposed(t *testing.T, raw any, id string) map[string]any {
	t.Helper()
	list, _ := raw.([]any)
	for _, item := range list {
		n, _ := item.(map[string]any)
		if n["id"] == id {
			return n
		}
	}
	t.Fatalf("id %s missing from proposed: %v", id, raw)
	return nil
}

func TestPreflightAndDryRun(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "Inbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	api := newAPI(t, nil)
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	res, err := http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{"path":`+jsonString(root)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()
	snap := waitSnapshot(t, srv.URL)
	file := firstFile(t, snap)
	rootN := firstFolder(t, snap)
	from := file["path"].(string)
	body := `{"imported":false,"items":[` +
		`{"id":"mkdir","i":0,"from":"People","to":` + jsonString(rootN["path"].(string)+"/People") + `,"type":"New","status":"Approved","action":"create","newName":"People","destinationParentId":` + jsonString(rootN["id"].(string)) + `,"targetIds":["people"],"revision":1},` +
		`{"id":"move","i":1,"from":` + jsonString(from) + `,"to":` + jsonString(rootN["path"].(string)+"/People/"+file["name"].(string)) + `,"type":"Move","status":"Approved","destinationParentId":"people","targetIds":[` + jsonString(file["id"].(string)) + `],"revision":1},` +
		`{"id":"skip","i":2,"from":` + jsonString(from) + `,"to":` + jsonString(rootN["path"].(string)+"/Inbox/"+file["name"].(string)) + `,"type":"Move","status":"Pending","destinationParentId":` + jsonString(folderNamed(snap, "Inbox")["id"].(string)) + `,"targetIds":[` + jsonString(file["id"].(string)) + `],"revision":1}` +
		`]}`
	res, err = http.Post(srv.URL+"/api/plan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	saved := readJSON(t, res)
	if saved["planId"] == nil {
		t.Fatalf("plan: %v", saved)
	}

	before := map[string]fileStamp{}
	stampTree(t, root, before)
	res, err = http.Post(srv.URL+"/api/preflight", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	pf := readJSON(t, res)
	if pf["ok"] != true || pf["executionEnabled"] != false || pf["runnable"] != float64(2) {
		t.Fatalf("preflight: %v", pf)
	}
	steps, _ := pf["steps"].([]any)
	if len(steps) != 2 {
		t.Fatalf("unapproved must be excluded: %v", pf["steps"])
	}
	if steps[0].(map[string]any)["operationId"] != "mkdir" || steps[1].(map[string]any)["operationId"] != "move" {
		t.Fatalf("order: %v", steps)
	}

	res, err = http.Post(srv.URL+"/api/dry-run", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()
	sum := waitDryRun(t, srv.URL)
	if sum["ok"] != true || sum["dryRun"] != true || sum["executionEnabled"] != false {
		t.Fatalf("dry-run: %v", sum)
	}
	assertTree(t, root, before)
	if _, err := os.Stat(filepath.Join(root, "People")); !os.IsNotExist(err) {
		t.Fatal("dry-run created People")
	}
	hist, err := api.store.ListHistory(saved["planId"].(string))
	if err != nil || len(hist) != 2 {
		t.Fatalf("journal: %d %v", len(hist), err)
	}

	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = http.Get(srv.URL + "/api/preflight")
	if err != nil {
		t.Fatal(err)
	}
	stale := readJSON(t, res)
	if stale["ok"] != false {
		t.Fatalf("stale preflight should fail: %v", stale)
	}

	res, err = http.Get(srv.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	st := readJSON(t, res)
	if st["executionEnabled"] != false {
		t.Fatalf("execution must stay off: %v", st)
	}
}

func firstFolder(t *testing.T, snap map[string]any) map[string]any {
	t.Helper()
	nodes, _ := snap["nodes"].([]any)
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		if n["kind"] == "folder" && (n["parentId"] == nil || n["parentId"] == "") {
			return n
		}
	}
	t.Fatalf("no root folder: %v", snap["nodes"])
	return nil
}

func folderNamed(snap map[string]any, name string) map[string]any {
	nodes, _ := snap["nodes"].([]any)
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		if n["kind"] == "folder" && n["name"] == name {
			return n
		}
	}
	return map[string]any{}
}

func waitDryRun(t *testing.T, base string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res, err := http.Get(base + "/api/dry-run")
		if err != nil {
			t.Fatal(err)
		}
		body := readJSON(t, res)
		if body["running"] != true {
			sum, _ := body["summary"].(map[string]any)
			if sum == nil {
				t.Fatalf("dry-run finished without summary: %v", body)
			}
			return sum
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for dry-run")
	return nil
}

type fileStamp struct {
	mod  int64
	size int64
	data string
}

func stampTree(t *testing.T, dir string, out map[string]fileStamp) {
	t.Helper()
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[path] = fileStamp{mod: info.ModTime().UnixNano(), size: info.Size(), data: string(b)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func assertTree(t *testing.T, dir string, before map[string]fileStamp) {
	t.Helper()
	after := map[string]fileStamp{}
	stampTree(t, dir, after)
	if len(after) != len(before) {
		t.Fatalf("tree changed: %d -> %d", len(before), len(after))
	}
	for path, a := range before {
		if after[path] != a {
			t.Fatalf("mutated %s", path)
		}
	}
}

func TestActivityAndReportAfterDryRun(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	api := newAPI(t, nil)
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	res, err := http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{"path":`+jsonString(root)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()
	snap := waitSnapshot(t, srv.URL)
	file := firstFile(t, snap)
	from := file["path"].(string)
	to := strings.TrimSuffix(from, file["name"].(string)) + "b.txt"
	body := `{"imported":false,"items":[{"id":"op1","i":0,"from":` + jsonString(from) + `,"to":` + jsonString(to) + `,"type":"Rename","status":"Approved","note":"clearer name","revision":1,"targetIds":[` + jsonString(file["id"].(string)) + `]}]}`
	res, err = http.Post(srv.URL+"/api/plan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	saved := readJSON(t, res)
	if saved["planId"] == nil {
		t.Fatalf("plan: %v", saved)
	}
	res, err = http.Post(srv.URL+"/api/dry-run", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()
	sum := waitDryRun(t, srv.URL)
	if sum["dryRun"] != true {
		t.Fatalf("dry-run: %v", sum)
	}

	res, err = http.Get(srv.URL + "/api/activity")
	if err != nil {
		t.Fatal(err)
	}
	act := readJSON(t, res)
	assertAudit(t, act, from, to, saved["planId"].(string))

	res, err = http.Get(srv.URL + "/api/report")
	if err != nil {
		t.Fatal(err)
	}
	rep := readJSON(t, res)
	assertAudit(t, rep, from, to, saved["planId"].(string))
	if rep["format"] != "DirectoryDoctor execution report" {
		t.Fatalf("format: %v", rep["format"])
	}

	res, err = http.Post(srv.URL+"/api/execute", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("execute must stay absent: %s", res.Status)
	}
	_ = res.Body.Close()
}

func assertAudit(t *testing.T, body map[string]any, from, to, planID string) {
	t.Helper()
	if body["dryRun"] != true {
		t.Fatalf("dryRun: %v", body)
	}
	if body["executionEnabled"] != false {
		t.Fatalf("executionEnabled: %v", body)
	}
	if body["recoverable"] != false {
		t.Fatalf("recoverable: %v", body)
	}
	recovery, _ := body["recovery"].(string)
	if !strings.Contains(recovery, "Dry-run steps cannot be rolled back") {
		t.Fatalf("recovery: %v", recovery)
	}
	if body["planId"] != planID {
		t.Fatalf("planId: %v", body["planId"])
	}
	events, _ := body["events"].([]any)
	var journal, decision, note bool
	for _, raw := range events {
		e, _ := raw.(map[string]any)
		kind, _ := e["kind"].(string)
		if kind == "journal" {
			journal = true
			if e["from"] != from || e["to"] != to {
				t.Fatalf("journal paths: %v", e)
			}
			if e["dryRun"] != true {
				t.Fatalf("journal dryRun: %v", e)
			}
			if e["at"] == nil || e["at"] == "" {
				t.Fatalf("journal timestamp: %v", e)
			}
			if e["recoverable"] != false {
				t.Fatalf("journal recoverable: %v", e)
			}
		}
		if kind == "decision" && e["decision"] == "approved" {
			decision = true
			if e["from"] != from || e["to"] != to {
				t.Fatalf("decision paths: %v", e)
			}
		}
		if kind == "note" && e["note"] == "clearer name" {
			note = true
		}
	}
	if !journal || !decision || !note {
		t.Fatalf("expected journal+decision+note: %v", events)
	}
}

func TestLLMSettingsHideKey(t *testing.T) {
	isolateConfig(t)
	secret := "sk-test-secret-do-not-leak"
	api := newAPI(t, nil)
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)

	res, err := http.Post(srv.URL+"/api/settings", "application/json", strings.NewReader(`{"llmProvider":"openai","llmModel":"gpt-4o-mini","llmAPIKey":"`+secret+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	saved := readJSON(t, res)
	if saved["hasKey"] != true {
		t.Fatalf("hasKey: %v", saved)
	}
	if blob, _ := json.Marshal(saved); strings.Contains(string(blob), secret) {
		t.Fatalf("settings response leaked key: %s", blob)
	}
	if _, ok := saved["llmAPIKey"]; ok {
		t.Fatalf("settings response included llmAPIKey: %v", saved)
	}

	res, err = http.Get(srv.URL + "/api/settings")
	if err != nil {
		t.Fatal(err)
	}
	got := readJSON(t, res)
	if got["hasKey"] != true || got["llmProvider"] != "openai" {
		t.Fatalf("get settings: %v", got)
	}
	if blob, _ := json.Marshal(got); strings.Contains(string(blob), secret) {
		t.Fatalf("get settings leaked key: %s", blob)
	}
	if _, ok := got["llmAPIKey"]; ok {
		t.Fatalf("GET settings included llmAPIKey: %v", got)
	}
	assertConfigJSONHidesKey(t, secret)

	res, err = http.Post(srv.URL+"/api/plan/generate", "application/json", strings.NewReader(`{"goal":"tidy"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusNotFound {
		t.Fatal(res.Status, readJSON(t, res))
	}
	missing := readJSON(t, res)
	if blob, _ := json.Marshal(missing); strings.Contains(string(blob), secret) {
		t.Fatalf("generate error leaked key: %s", blob)
	}

	res, err = http.Post(srv.URL+"/api/settings", "application/json", strings.NewReader(`{"clearKey":true}`))
	if err != nil {
		t.Fatal(err)
	}
	cleared := readJSON(t, res)
	if cleared["hasKey"] != false {
		t.Fatalf("clear: %v", cleared)
	}
	if config.HasLLMKey() {
		t.Fatal("vault still has key after clear")
	}
}

func TestLLMDummyMaskNotStored(t *testing.T) {
	isolateConfig(t)
	api := newAPI(t, nil)
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)

	body := `{"llmProvider":"openai","llmAPIKey":"••••••••••••••••"}`
	res, err := http.Post(srv.URL+"/api/settings", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	got := readJSON(t, res)
	if got["hasKey"] != false {
		t.Fatalf("dummy treated as key: %v", got)
	}
	if config.HasLLMKey() {
		t.Fatal("dummy stored in vault")
	}
	if _, ok := got["llmAPIKey"]; ok {
		t.Fatalf("response included llmAPIKey: %v", got)
	}
}

func TestLLMModelsNeedKeyAndHideKey(t *testing.T) {
	isolateConfig(t)
	secret := "sk-test-secret-do-not-leak"
	api := newAPI(t, nil)
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)

	res, err := http.Get(srv.URL + "/api/settings/models?llmAPIKey=" + url.QueryEscape(secret))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusBadRequest {
		t.Fatal(res.Status, readJSON(t, res))
	}
	missing := readJSON(t, res)
	errObj, _ := missing["error"].(map[string]any)
	msg, _ := errObj["message"].(string)
	if errObj["code"] != "no_key" || !strings.Contains(msg, "API key") {
		t.Fatalf("empty key: %v", missing)
	}
	if blob, _ := json.Marshal(missing); strings.Contains(string(blob), secret) {
		t.Fatalf("no-key response leaked key: %s", blob)
	}

	var gotAuth, gotPath, gotRawQuery string
	models := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotRawQuery = r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []any{
				map[string]any{"id": "gpt-4o"},
				map[string]any{"id": "gpt-4o-mini"},
			},
		})
	}))
	t.Cleanup(models.Close)

	res, err = http.Post(srv.URL+"/api/settings", "application/json", strings.NewReader(`{"llmProvider":"compatible","llmBaseURL":`+jsonString(models.URL+"/v1")+`,"llmAPIKey":`+jsonString(secret)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	saved := readJSON(t, res)
	if saved["hasKey"] != true {
		t.Fatalf("hasKey: %v", saved)
	}
	if blob, _ := json.Marshal(saved); strings.Contains(string(blob), secret) {
		t.Fatalf("settings response leaked key: %s", blob)
	}
	if _, ok := saved["llmAPIKey"]; ok {
		t.Fatalf("settings response included llmAPIKey: %v", saved)
	}
	assertConfigJSONHidesKey(t, secret)

	res, err = http.Get(srv.URL + "/api/settings/models")
	if err != nil {
		t.Fatal(err)
	}
	got := readJSON(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("models: %d %v", res.StatusCode, got)
	}
	if blob, _ := json.Marshal(got); strings.Contains(string(blob), secret) {
		t.Fatalf("models response leaked key: %s", blob)
	}
	ids, _ := got["models"].([]any)
	if len(ids) != 2 || ids[0] != "gpt-4o" || ids[1] != "gpt-4o-mini" {
		t.Fatalf("model ids: %v", got["models"])
	}
	if gotAuth != "Bearer "+secret {
		t.Fatalf("auth: %q", gotAuth)
	}
	if !strings.HasSuffix(gotPath, "/models") {
		t.Fatalf("path: %s", gotPath)
	}
	if gotRawQuery != "" {
		t.Fatalf("provider request carried a query: %s", gotRawQuery)
	}
}

func TestLLMGenerateStripsApprovalAndHidesKey(t *testing.T) {
	isolateConfig(t)
	secret := "sk-test-secret-do-not-leak"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	var snapID, fileID, gotAuth string
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		plan := map[string]any{
			"schemaVersion": "0.1", "id": "llm-plan", "snapshotId": snapID,
			"operations": []any{map[string]any{
				"id": "op1", "revision": 1, "action": "rename",
				"targetIds": []string{fileID}, "newName": "b.txt", "decision": "approved",
			}},
		}
		content, _ := json.Marshal(plan)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": "```json\n" + string(content) + "\n```"}}},
		})
	}))
	t.Cleanup(llm.Close)

	var logs bytes.Buffer
	api := newAPI(t, nil)
	api.Log = slog.New(slog.NewJSONHandler(&logs, nil))
	if err := config.SetLLMKey(secret); err != nil {
		t.Fatal(err)
	}
	api.cfg.LLMProvider = "compatible"
	api.cfg.LLMBaseURL = llm.URL + "/v1"
	api.cfg.LLMModel = "test-model"
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)

	res, err := http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{"path":`+jsonString(root)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()
	snap := waitSnapshot(t, srv.URL)
	file := firstFile(t, snap)
	snapID, _ = snap["id"].(string)
	fileID, _ = file["id"].(string)

	res, err = http.Post(srv.URL+"/api/plan/generate", "application/json", strings.NewReader(`{"goal":"Rename a.txt to b.txt"}`))
	if err != nil {
		t.Fatal(err)
	}
	out := readJSON(t, res)
	if out["ok"] != true {
		t.Fatalf("generate: %v", out)
	}
	item := reviewItem(t, out, 0)
	if item["status"] != "Pending" || item["decision"] != "pending" {
		t.Fatalf("generated approval must be pending: %v", item)
	}
	if blob, _ := json.Marshal(out); strings.Contains(string(blob), secret) {
		t.Fatalf("generate response leaked key: %s", blob)
	}
	if gotAuth != "Bearer "+secret {
		t.Fatalf("auth: %q", gotAuth)
	}
	if strings.Contains(logs.String(), secret) {
		t.Fatalf("logs leaked key: %s", logs.String())
	}

	res, err = http.Get(srv.URL + "/api/snapshot")
	if err != nil {
		t.Fatal(err)
	}
	still := readJSON(t, res)
	if _, ok := still["review"]; ok {
		t.Fatalf("generate must not persist: %v", still["review"])
	}
	res, err = http.Get(srv.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	st := readJSON(t, res)
	if st["executionEnabled"] != false {
		t.Fatalf("execution must stay off: %v", st)
	}
}

func TestLLMErrorRedactsKey(t *testing.T) {
	isolateConfig(t)
	secret := "sk-test-secret-do-not-leak"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key ` + secret + `"}}`))
	}))
	t.Cleanup(llm.Close)

	var logs bytes.Buffer
	api := newAPI(t, nil)
	api.Log = slog.New(slog.NewJSONHandler(&logs, nil))
	if err := config.SetLLMKey(secret); err != nil {
		t.Fatal(err)
	}
	api.cfg.LLMBaseURL = llm.URL + "/v1"
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)

	res, err := http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{"path":`+jsonString(root)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	_ = waitSnapshot(t, srv.URL)

	res, err = http.Post(srv.URL+"/api/plan/generate", "application/json", strings.NewReader(`{"goal":"tidy"}`))
	if err != nil {
		t.Fatal(err)
	}
	body := readJSON(t, res)
	if res.StatusCode == http.StatusOK {
		t.Fatalf("expected llm failure: %v", body)
	}
	if blob, _ := json.Marshal(body); strings.Contains(string(blob), secret) {
		t.Fatalf("error leaked key: %s", blob)
	}
	if strings.Contains(logs.String(), secret) {
		t.Fatalf("logs leaked key: %s", logs.String())
	}
}

func TestScanManyPaths(t *testing.T) {
	isolateConfig(t)
	base := t.TempDir()
	downloads := filepath.Join(base, "Downloads")
	docs := filepath.Join(base, "Documents")
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(downloads, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "b.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	api := newAPI(t, nil)
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)

	res, err := http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{"paths":[`+jsonString(downloads)+`,`+jsonString(docs)+`]}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()

	snap := waitSnapshot(t, srv.URL)
	roots, _ := snap["roots"].([]any)
	if len(roots) != 2 {
		t.Fatalf("snapshot roots: %v", snap["roots"])
	}
	nodes, _ := snap["nodes"].([]any)
	found := map[string]bool{}
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		if p, _ := n["path"].(string); p != "" {
			found[p] = true
		}
	}
	if !found["Downloads/a.txt"] || !found["Documents/b.txt"] {
		t.Fatalf("nodes: %v", found)
	}

	api.Close()
	api2 := newAPI(t, nil)
	t.Cleanup(api2.Close)
	if api2.snap == nil || len(api2.snap.Roots) != 2 {
		t.Fatalf("resume roots: %+v", api2.snap)
	}
}

func TestScanManyAfterSingleRoot(t *testing.T) {
	isolateConfig(t)
	base := t.TempDir()
	downloads := filepath.Join(base, "Downloads")
	docs := filepath.Join(base, "Documents")
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(downloads, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "b.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	api := newAPI(t, nil)
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)

	res, err := http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{"path":`+jsonString(downloads)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()
	first := waitSnapshot(t, srv.URL)
	firstID, _ := first["id"].(string)

	res, err = http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{"paths":[`+jsonString(downloads)+`,`+jsonString(docs)+`]}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(res.Status, readJSON(t, res))
	}
	_ = res.Body.Close()

	deadline := time.Now().Add(5 * time.Second)
	var snap map[string]any
	for time.Now().Before(deadline) {
		st, err := http.Get(srv.URL + "/api/status")
		if err != nil {
			t.Fatal(err)
		}
		status := readJSON(t, st)
		scan, _ := status["scan"].(map[string]any)
		if scan["running"] == true {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if errMsg, _ := scan["error"].(string); errMsg != "" {
			t.Fatalf("scan error: %s", errMsg)
		}
		if id, _ := status["snapshotId"].(string); id != "" && id != firstID {
			snap = waitSnapshot(t, srv.URL)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if snap == nil {
		t.Fatal("timed out waiting for multi-root snapshot")
	}
	roots, _ := snap["roots"].([]any)
	if len(roots) != 2 {
		t.Fatalf("snapshot roots: %v", snap["roots"])
	}

	api.Close()
	api2 := newAPI(t, nil)
	t.Cleanup(api2.Close)
	if api2.snap == nil || len(api2.snap.Roots) != 2 {
		t.Fatalf("resume roots: %+v", api2.snap)
	}
}

func TestScanRequiresPath(t *testing.T) {
	isolateConfig(t)
	api := newAPI(t, nil)
	api.cfg.LastDirectory = ""
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	res, err := http.Post(srv.URL+"/api/scan", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusBadRequest {
		t.Fatal(res.Status)
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func readJSON(t *testing.T, res *http.Response) map[string]any {
	t.Helper()
	defer res.Body.Close()
	var m map[string]any
	if err := json.NewDecoder(res.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestPackageGenerationAndProviderBinding(t *testing.T) {
	isolateConfig(t)
	api := newAPI(t, nil)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		for _, term := range []string{"schemaVersion", "dependsOn", "destinationParentId", "0.2", "File-f1", "DirectoryDoctor planning method", defaultPlanningBrief} {
			if !strings.Contains(string(raw), term) {
				t.Errorf("missing %s", term)
			}
		}
		for _, term := range []string{"employee.pdf", "private.docx", "C:/Users", "Checklists"} {
			if strings.Contains(string(raw), term) {
				t.Errorf("leaked %s", term)
			}
		}
		plan := `{"schemaVersion":"0.2","id":"draft","snapshotId":"s1","operations":[{"id":"a","action":"create","targetIds":["new"],"newName":"People","destinationParentId":"root","decision":"pending","revision":1},{"id":"b","action":"move","targetIds":["f1"],"destinationParentId":"new","dependsOn":["a"],"reason":"Group files","risk":"low","revision":1,"decision":"pending"}]}`
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": plan}}}})
	}))
	defer mock.Close()
	api.snap = &scanner.Snapshot{ID: "s1", Nodes: []scanner.Node{
		{ID: "root", Name: "HR", Path: "HR", Kind: "folder"},
		{ID: "f1", Name: "employee.pdf", Path: "HR/employee.pdf", Kind: "file", ParentID: "root"},
		{ID: "f2", Name: "private.docx", Path: "HR/private.docx", Kind: "file", ParentID: "root"},
	}}
	api.cfg.LLMProvider = "compatible"
	api.cfg.LLMBaseURL = mock.URL
	api.cfg.LLMModel = "demo"
	if err := config.SetLLMKey("synthetic"); err != nil {
		t.Fatal(err)
	}
	handler := api.Handler()
	post := func(path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader(body)))
		return w
	}
	if w := post("/api/settings", `{"llmProvider":"openai"}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	w := post("/api/plan/generate", `{"snapshotId":"s1","scope":["root","f1"],"mask":true,"model":"demo","endpoint":"`+mock.URL+`"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "HR/People/employee.pdf") || !strings.Contains(w.Body.String(), "Group files") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestGeneratedConflictReturnsPendingRepair(t *testing.T) {
	isolateConfig(t)
	api := newAPI(t, nil)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plan := `{"schemaVersion":"0.2","id":"draft","snapshotId":"s1","operations":[{"id":"op-05","action":"rename","targetIds":["f"],"newName":"One","revision":1,"decision":"approved"},{"id":"op-09","action":"rename","targetIds":["f"],"newName":"Two","revision":1,"decision":"approved"}]}`
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": plan}}}})
	}))
	defer mock.Close()
	api.snap = &scanner.Snapshot{ID: "s1", Nodes: []scanner.Node{{ID: "root", Name: "HR", Kind: "folder", Path: "HR"}, {ID: "f", Name: "Old", ParentID: "root", Kind: "file", Path: "HR/Old"}}}
	api.cfg.LLMProvider = "compatible"
	api.cfg.LLMBaseURL = mock.URL
	if err := config.SetLLMKey("synthetic"); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	api.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/api/plan/generate", strings.NewReader(`{"scope":["root","f"]}`)))
	body := w.Body.String()
	if w.Code != 400 || !strings.Contains(body, "repairPlan") || !strings.Contains(body, "conflicting_operation") || strings.Count(body, `"decision":"pending"`) != 2 {
		t.Fatal(w.Code, body)
	}
}

func TestDuplicateComparisonScope(t *testing.T) {
	isolateConfig(t)
	api := newAPI(t, nil)
	dir := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("match"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := scanner.Scan(context.Background(), scanner.Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	api.snap = &s
	post := func(snapshot string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]any{"snapshotId": snapshot, "scope": []string{s.Nodes[1].ID, s.Nodes[2].ID}})
		w := httptest.NewRecorder()
		api.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/api/duplicates", strings.NewReader(string(raw))))
		return w
	}
	if w := post("wrong"); w.Code != 409 {
		t.Fatal(w.Code)
	}
	w := post(s.ID)
	var report scanner.DuplicateCheck
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil || report.Checked != 2 || len(report.Pairs) != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
}
