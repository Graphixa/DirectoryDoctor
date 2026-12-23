package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Graphixa/DirectoryDoctor/internal/config"
	"github.com/Graphixa/DirectoryDoctor/internal/executor"
	"github.com/Graphixa/DirectoryDoctor/internal/planner"
	"github.com/Graphixa/DirectoryDoctor/internal/scanner"
	"github.com/Graphixa/DirectoryDoctor/internal/storage"
)

type API struct {
	Log  *slog.Logger
	Pick func() ([]string, error)

	mu      sync.Mutex
	cfg     config.File
	store   *storage.Store
	snap    *scanner.Snapshot
	review  *storage.Review
	scan    scanState
	run     runState
	lastRun *executor.Summary
	cancel  context.CancelFunc

	// ponytail: in-memory GET /models cache; persist if a second window needs the catalog.
	modelsCacheKey string
	modelsCache    []string
}

type scanState struct {
	Running bool   `json:"running"`
	Path    string `json:"path,omitempty"`
	Visited int    `json:"visited"`
	Errors  int    `json:"errors"`
	Current string `json:"current,omitempty"`
	Err     string `json:"error,omitempty"`
}

type runState struct {
	Running bool   `json:"running"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Current string `json:"current,omitempty"`
	Err     string `json:"error,omitempty"`
}

type status struct {
	Native           bool              `json:"native"`
	ExecutionEnabled bool              `json:"executionEnabled"`
	Root             string            `json:"root,omitempty"`
	Roots            []scanner.RootRef `json:"roots,omitempty"`
	DisplayPrefix    string            `json:"displayPrefix,omitempty"`
	Name             string            `json:"name,omitempty"`
	LastDirectory    string            `json:"lastDirectory,omitempty"`
	SnapshotID       string            `json:"snapshotId,omitempty"`
	NodeCount        int               `json:"nodeCount,omitempty"`
	ErrorCount       int               `json:"errorCount,omitempty"`
	Created          string            `json:"created,omitempty"`
	PlanID           string            `json:"planId,omitempty"`
	ReviewCount      int               `json:"reviewCount,omitempty"`
	Scan             scanState         `json:"scan"`
	DryRun           runState          `json:"dryRun"`
}

func New(log *slog.Logger, pick func() ([]string, error)) *API {
	if log == nil {
		log = slog.Default()
	}
	a := &API{Log: log, Pick: pick, cfg: config.Load()}
	path, err := config.DBPath()
	if err != nil {
		a.Log.Error("db path", "err", err)
		return a
	}
	st, err := storage.Open(path)
	if err != nil {
		a.Log.Error("open db", "err", err)
		return a
	}
	a.store = st
	if a.cfg.LastDirectory == "" {
		a.cfg.LastDirectory = st.Pref("last_directory")
	}
	sess, err := st.LoadSession()
	if err != nil {
		a.Log.Error("load session", "err", err)
		return a
	}
	if sess.Snapshot != nil {
		a.snap = sess.Snapshot
	}
	if sess.Review != nil && len(sess.Review.Items) > 0 {
		a.review = sess.Review
	}
	return a
}

func (a *API) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != nil {
		_ = a.store.Close()
		a.store = nil
	}
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", a.getStatus)
	mux.HandleFunc("GET /api/settings", a.getSettings)
	mux.HandleFunc("POST /api/settings", a.postSettings)
	mux.HandleFunc("GET /api/settings/models", a.getModels)
	mux.HandleFunc("POST /api/directory", a.postDirectory)
	mux.HandleFunc("POST /api/scan", a.postScan)
	mux.HandleFunc("POST /api/duplicates", a.postDuplicates)
	mux.HandleFunc("GET /api/scan", a.getScan)
	mux.HandleFunc("POST /api/scan/cancel", a.postCancel)
	mux.HandleFunc("GET /api/snapshot", a.getSnapshot)
	mux.HandleFunc("POST /api/plan", a.postPlan)
	mux.HandleFunc("POST /api/plan/generate", a.postGenerate)
	mux.HandleFunc("GET /api/preflight", a.getPreflight)
	mux.HandleFunc("POST /api/preflight", a.getPreflight)
	mux.HandleFunc("GET /api/dry-run", a.getDryRun)
	mux.HandleFunc("POST /api/dry-run", a.postDryRun)
	mux.HandleFunc("POST /api/dry-run/cancel", a.postCancel)
	mux.HandleFunc("GET /api/activity", a.getActivity)
	mux.HandleFunc("GET /api/report", a.getActivity)
	return mux
}

type llmPublic struct {
	LLMProvider string            `json:"llmProvider"`
	LLMBaseURL  string            `json:"llmBaseURL"`
	LLMModel    string            `json:"llmModel"`
	HasKey      bool              `json:"hasKey"`
	Providers   []llmProviderInfo `json:"providers"`
}

func publicLLM(cfg config.File) llmPublic {
	provider := cfg.LLMProvider
	if provider == "" {
		provider = "openai"
	}
	model := cfg.LLMModel
	if model == "" {
		model = defaultLLMModel
	}
	return llmPublic{
		LLMProvider: provider,
		LLMBaseURL:  cfg.LLMBaseURL,
		LLMModel:    model,
		HasKey:      config.HasLLMKey(),
		Providers:   llmProviders,
	}
}

func (a *API) getStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.status())
}

func (a *API) getSettings(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, publicLLM(cfg))
}

func (a *API) postSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LLMProvider string  `json:"llmProvider"`
		LLMBaseURL  string  `json:"llmBaseURL"`
		LLMModel    string  `json:"llmModel"`
		LLMAPIKey   *string `json:"llmAPIKey"`
		ClearKey    bool    `json:"clearKey"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil && err != io.EOF {
		writeErr(w, http.StatusBadRequest, "invalid_json", "Request is not valid JSON.")
		return
	}
	if req.LLMProvider != "" && !knownLLMProvider(req.LLMProvider) {
		writeErr(w, http.StatusBadRequest, "invalid_provider", "Use openai, openrouter, groq, or compatible.")
		return
	}
	if req.LLMProvider == "compatible" && strings.TrimSpace(req.LLMBaseURL) == "" {
		writeErr(w, http.StatusBadRequest, "invalid_url", errNoLLMBase.Error())
		return
	}
	if strings.TrimSpace(req.LLMBaseURL) != "" {
		if _, err := chatURL(req.LLMBaseURL); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_url", err.Error())
			return
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	cfg := a.cfg
	if req.LLMProvider != "" {
		cfg.LLMProvider = req.LLMProvider
		cfg.LLMBaseURL = ""
		if req.LLMProvider == "compatible" {
			cfg.LLMBaseURL = strings.TrimSpace(req.LLMBaseURL)
		}
	} else if req.LLMBaseURL != "" {
		writeErr(w, 400, "invalid_url", "Select the compatible provider first.")
		return
	}
	if req.LLMModel != "" {
		cfg.LLMModel = strings.TrimSpace(req.LLMModel)
	}
	oldBase, _ := resolveBase(a.cfg)
	newBase, _ := resolveBase(cfg)
	oldKey, keyErr := config.LLMKey()
	if keyErr != nil {
		writeErr(w, 500, "persist_failed", "Cannot access the credential store.")
		return
	}
	if oldKey != "" && oldBase != newBase && !req.ClearKey {
		writeErr(w, 400, "provider_changed", "Remove the saved key before changing endpoints.")
		return
	}
	if req.ClearKey {
		if err := config.ClearLLMKey(); err != nil {
			a.Log.Error("llm key clear failed", "err", err)
			writeErr(w, http.StatusInternalServerError, "persist_failed", "Could not remove the API key.")
			return
		}
	} else if req.LLMAPIKey != nil {
		key := strings.TrimSpace(*req.LLMAPIKey)
		if key != "" && !dummyLLMKey(key) {
			if err := config.SetLLMKey(key); err != nil {
				a.Log.Error("llm key store failed", "err", err)
				writeErr(w, http.StatusInternalServerError, "persist_failed", "Could not store the API key.")
				return
			}
		}
	}
	if err := config.Save(cfg); err != nil {
		if req.ClearKey || req.LLMAPIKey != nil {
			_ = config.SetLLMKey(oldKey)
		}
		a.Log.Error("config save failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "persist_failed", "Could not save settings.")
		return
	}
	a.cfg = cfg
	a.modelsCacheKey = ""
	a.modelsCache = nil
	writeJSON(w, http.StatusOK, publicLLM(cfg))
}

func (a *API) getModels(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	cfg := a.cfg
	cacheKey := cfg.LLMProvider + "\n" + strings.TrimSpace(cfg.LLMBaseURL)
	if a.modelsCache != nil && a.modelsCacheKey == cacheKey {
		ids := append([]string(nil), a.modelsCache...)
		model := publicLLM(cfg).LLMModel
		a.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"models": ids, "llmModel": model})
		return
	}
	key, err := config.LLMKey()
	a.mu.Unlock()
	if err != nil {
		a.Log.Error("llm key read failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "persist_failed", "Could not read the stored API key.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), modelsTimeout)
	defer cancel()
	ids, err := listLLMModels(ctx, cfg, key)
	if err != nil {
		msg := redact(err.Error(), key)
		switch {
		case errors.Is(err, errNoLLMKey):
			writeErr(w, http.StatusBadRequest, "no_key", msg)
		case errors.Is(err, errNoLLMBase):
			writeErr(w, http.StatusBadRequest, "invalid_url", msg)
		default:
			writeErr(w, http.StatusBadGateway, "llm_failed", msg)
		}
		return
	}
	a.mu.Lock()
	a.modelsCacheKey = cacheKey
	a.modelsCache = ids
	model := publicLLM(a.cfg).LLMModel
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"models": ids, "llmModel": model})
}

func (a *API) postGenerate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Goal       string   `json:"goal"`
		SnapshotID string   `json:"snapshotId"`
		Scope      []string `json:"scope"`
		Mask       bool     `json:"mask"`
		Endpoint   string   `json:"endpoint"`
		Model      string   `json:"model"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil && err != io.EOF {
		writeErr(w, http.StatusBadRequest, "invalid_json", "Request is not valid JSON.")
		return
	}
	a.mu.Lock()
	snap := a.snap
	cfg := a.cfg
	key, err := config.LLMKey()
	a.mu.Unlock()
	if snap == nil {
		writeErr(w, 404, "no_snapshot", "Scan a directory first.")
		return
	}
	base, _ := resolveBase(cfg)
	if req.SnapshotID != "" && (req.SnapshotID != snap.ID || req.Endpoint != base || req.Model != publicLLM(cfg).LLMModel) {
		writeErr(w, 409, "changed", "Snapshot or settings changed. Refresh before generating.")
		return
	}
	filtered := *snap
	allowed := map[string]bool{}
	if req.Scope != nil {
		for _, id := range req.Scope {
			allowed[id] = true
		}
		filtered.Nodes = nil
		for _, n := range snap.Nodes {
			if !allowed[n.ID] {
				continue
			}
			if req.Mask && n.Kind == "file" {
				n.Name = "File-" + n.ID
			}
			filtered.Nodes = append(filtered.Nodes, n)
		}
		if len(filtered.Nodes) == 0 || len(filtered.Nodes) != len(allowed) {
			writeErr(w, 400, "scope", "Invalid or empty planning scope.")
			return
		}
	}
	if err != nil {
		a.Log.Error("llm key read failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "persist_failed", "Could not read the stored API key.")
		return
	}
	if key == "" {
		writeErr(w, http.StatusBadRequest, "no_key", "Save an API key in Settings first.")
		return
	}
	a.Log.Info("llm generate started", "snapshot", snap.ID, "nodes", len(snap.Nodes), "model", cfg.LLMModel, "provider", cfg.LLMProvider)
	ctx, cancel := context.WithTimeout(r.Context(), llmTimeout)
	defer cancel()
	raw, err := askLLM(ctx, cfg, key, req.Goal, &filtered)
	if err != nil {
		a.Log.Error("llm generate failed", "snapshot", snap.ID)
		writeErr(w, http.StatusBadGateway, "llm_failed", redact(err.Error(), key))
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.snap == nil || a.snap.ID != snap.ID {
		writeErr(w, http.StatusConflict, "snapshot_changed", "The snapshot changed during generation. Scan again.")
		return
	}
	plan, _, findings := planner.Import(a.snap.Planner(), raw)
	if len(findings) == 1 && findings[0].Code == "empty_plan" {
		writeErr(w, 422, "empty_plan", "No changes proposed. Try a more specific goal.")
		return
	}
	if req.Scope != nil {
		for _, op := range plan.Operations {
			if op.Action == planner.Create && len(op.TargetIDs) == 1 {
				allowed[op.TargetIDs[0]] = true
			}
			for _, id := range op.TargetIDs {
				if !allowed[id] || op.DestinationParentID != "" && !allowed[op.DestinationParentID] {
					writeErr(w, 422, "scope", "Plan refers to a node outside the shared scope.")
					return
				}
			}
		}
	}
	if fatal := planner.ImportErrors(findings); len(fatal) > 0 {
		// Keep rejected AI proposals editable locally. Never persist a failed preview.
		for _, f := range fatal {
			if f.Code == "conflicting_operation" {
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"error":    map[string]string{"code": "invalid_plan", "message": "Multiple changes target the same item."},
					"findings": fatal, "repairPlan": planner.ResetDecisions(plan),
				})
				return
			}
		}
		writePlanErr(w, fatal)
		return
	}
	rev := storage.Review{PlanID: plan.ID, Imported: true, Items: reviewItems(a.snap, plan, findings)}
	writeJSON(w, http.StatusOK, struct {
		storage.Review
		OK       bool              `json:"ok"`
		Findings []planner.Finding `json:"findings,omitempty"`
		Proposed []proposedNode    `json:"proposed,omitempty"`
		Plan     planner.Plan      `json:"plan"`
	}{Review: rev, OK: true, Findings: findings, Proposed: projectProposed(a.snap, &rev), Plan: plan})
}

func (a *API) status() status {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := status{
		Native:           true,
		ExecutionEnabled: executor.Enabled,
		LastDirectory:    a.cfg.LastDirectory,
		Scan:             a.scan,
		DryRun:           a.run,
	}
	if a.snap != nil {
		s.Root = a.snap.Root
		s.Roots = snapshotRoots(a.snap)
		s.DisplayPrefix = displayPrefix(a.snap.Root)
		s.Name = snapshotName(a.snap)
		if len(s.Roots) > 1 {
			s.DisplayPrefix = commonParent(s.Roots)
		}
		s.SnapshotID = a.snap.ID
		s.NodeCount = len(a.snap.Nodes)
		s.ErrorCount = len(a.snap.Errors)
		s.Created = a.snap.Created
	}
	if a.review != nil {
		s.PlanID = a.review.PlanID
		s.ReviewCount = len(a.review.Items)
	}
	return s
}

func (a *API) postDirectory(w http.ResponseWriter, r *http.Request) {
	if a.Pick == nil {
		writeErr(w, http.StatusNotImplemented, "unsupported", "Folder picker is not available.")
		return
	}
	paths, err := a.Pick()
	if err != nil {
		a.Log.Error("directory picker failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "picker_failed", err.Error())
		return
	}
	kept := make([]string, 0, len(paths))
	for _, path := range paths {
		if strings.TrimSpace(path) != "" {
			kept = append(kept, path)
		}
	}
	if len(kept) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": kept[0], "paths": kept})
}

func (a *API) postScan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path     string   `json:"path"`
		Paths    []string `json:"paths"`
		MaxDepth int      `json:"maxDepth"`
		Exclude  []string `json:"exclude"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil && err != io.EOF {
		writeErr(w, http.StatusBadRequest, "invalid_json", "Request is not valid JSON.")
		return
	}
	a.mu.Lock()
	paths := append([]string(nil), req.Paths...)
	if len(paths) == 0 && strings.TrimSpace(req.Path) != "" {
		paths = []string{req.Path}
	}
	if len(paths) == 0 && a.snap != nil {
		for _, r := range snapshotRoots(a.snap) {
			paths = append(paths, r.Path)
		}
	}
	if len(paths) == 0 && a.cfg.LastDirectory != "" {
		paths = []string{a.cfg.LastDirectory}
	}
	if a.scan.Running || a.run.Running {
		a.mu.Unlock()
		writeErr(w, http.StatusConflict, "scan_running", "A scan is already running.")
		return
	}
	if len(paths) == 0 {
		a.mu.Unlock()
		writeErr(w, http.StatusBadRequest, "missing_path", "Select a directory to scan.")
		return
	}
	if req.MaxDepth == 0 {
		req.MaxDepth = a.cfg.MaxDepth
	}
	if len(req.Exclude) == 0 {
		req.Exclude = a.cfg.Exclude
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.scan = scanState{Running: true, Path: strings.Join(paths, " · ")}
	a.mu.Unlock()

	go a.runScan(ctx, paths, req.MaxDepth, req.Exclude)
	writeJSON(w, http.StatusAccepted, a.status())
}

func (a *API) runScan(ctx context.Context, paths []string, maxDepth int, exclude []string) {
	label := strings.Join(paths, " · ")
	a.Log.Info("scan started", "path", label)
	start := time.Now()
	snap, err := scanner.Scan(ctx, scanner.Options{
		Root:     paths[0],
		Roots:    paths,
		MaxDepth: maxDepth,
		Exclude:  exclude,
		Progress: func(p scanner.Progress) {
			a.mu.Lock()
			a.scan.Visited = p.Visited
			a.scan.Errors = p.Errors
			a.scan.Current = p.Current
			a.mu.Unlock()
		},
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	a.scan.Running = false
	a.cancel = nil
	if err != nil {
		a.scan.Err = err.Error()
		a.Log.Error("scan failed", "path", label, "err", err, "dur", time.Since(start))
		return
	}
	if a.store != nil {
		if err := a.store.SaveSnapshot(snap); err != nil {
			a.scan.Err = "Could not save the scan."
			a.Log.Error("persist snapshot", "err", err)
			a.Log.Error("scan failed", "path", label, "err", err, "dur", time.Since(start))
			return
		}
	}
	a.snap = &snap
	a.review = nil
	a.scan.Visited = len(snap.Nodes)
	a.scan.Errors = len(snap.Errors)
	a.scan.Err = ""
	a.cfg.LastDirectory = snap.Root
	if err := config.Save(a.cfg); err != nil {
		a.Log.Error("config save failed", "err", err)
	}
	a.Log.Info("scan finished", "path", label, "nodes", len(snap.Nodes), "errors", len(snap.Errors), "id", snap.ID, "dur", time.Since(start))
}

func (a *API) getScan(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.status())
}

func (a *API) postCancel(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	cancel := a.cancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, a.status())
}

func (a *API) getSnapshot(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	snap := a.snap
	rev := a.review
	a.mu.Unlock()
	if snap == nil {
		writeErr(w, http.StatusNotFound, "no_snapshot", "Scan a directory first.")
		return
	}
	if rev == nil || len(rev.Items) == 0 {
		writeJSON(w, http.StatusOK, snap)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		scanner.Snapshot
		Review   *storage.Review `json:"review,omitempty"`
		Proposed []proposedNode  `json:"proposed,omitempty"`
	}{Snapshot: *snap, Review: rev, Proposed: projectProposed(snap, rev)})
}

func (a *API) postPlan(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_json", "Request is not valid JSON.")
		return
	}
	var probe struct {
		Preview       bool            `json:"preview"`
		Imported      bool            `json:"imported"`
		PlanID        string          `json:"planId"`
		Items         json.RawMessage `json:"items"`
		Plan          json.RawMessage `json:"plan"`
		SchemaVersion string          `json:"schemaVersion"`
		Operations    json.RawMessage `json:"operations"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_json", "Request is not valid JSON.")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.snap == nil {
		writeErr(w, http.StatusNotFound, "no_snapshot", "Scan a directory first.")
		return
	}
	if a.store == nil {
		writeErr(w, http.StatusServiceUnavailable, "no_store", "Persistence is unavailable.")
		return
	}

	planRaw := probe.Plan
	if len(planRaw) == 0 && probe.SchemaVersion != "" && len(probe.Items) == 0 {
		planRaw = raw
	}
	if len(planRaw) > 0 {
		plan, _, findings := planner.Import(a.snap.Planner(), planRaw)
		if fatal := planner.ImportErrors(findings); len(fatal) > 0 {
			writePlanErr(w, fatal)
			return
		}
		req := storage.Review{PlanID: plan.ID, Imported: true, Items: reviewItems(a.snap, plan, findings)}
		if probe.Preview {
			writeJSON(w, http.StatusOK, struct {
				storage.Review
				OK       bool              `json:"ok"`
				Findings []planner.Finding `json:"findings,omitempty"`
				Proposed []proposedNode    `json:"proposed,omitempty"`
			}{Review: req, OK: true, Findings: findings, Proposed: projectProposed(a.snap, &req)})
			return
		}
		a.writeSavedReview(w, req, true)
		return
	}

	var req storage.Review
	if err := json.Unmarshal(raw, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_json", "Request is not valid JSON.")
		return
	}
	if req.PlanID == "" {
		req.PlanID = "plan-" + a.snap.ID
	}
	req, findings := a.prepareReview(req, req.Imported)
	if req.Imported {
		if fatal := planner.ImportErrors(planner.Annotate(findings)); len(fatal) > 0 {
			writePlanErr(w, fatal)
			return
		}
	}
	a.writeSavedReview(w, req, req.Imported)
}

func (a *API) writeSavedReview(w http.ResponseWriter, req storage.Review, imported bool) {
	if err := a.store.SaveReview(a.snap.ID, req, imported); err != nil {
		a.Log.Error("persist plan", "err", err)
		writeErr(w, http.StatusInternalServerError, "persist_failed", "Could not save the review.")
		return
	}
	rev, err := a.store.LoadReview(req.PlanID)
	if err != nil {
		a.Log.Error("load plan", "err", err)
		writeErr(w, http.StatusInternalServerError, "persist_failed", "Could not save the review.")
		return
	}
	a.review = &rev
	writeJSON(w, http.StatusOK, struct {
		storage.Review
		Proposed []proposedNode `json:"proposed,omitempty"`
	}{Review: rev, Proposed: projectProposed(a.snap, &rev)})
}

func (a *API) prepareReview(req storage.Review, imported bool) (storage.Review, []planner.Finding) {
	prev := map[string]storage.ReviewItem{}
	if a.review != nil {
		for _, it := range a.review.Items {
			prev[it.ID] = it
		}
	}
	for i := range req.Items {
		item := &req.Items[i]
		resolveIDs(item, a.snap)
		if item.ID == "" {
			item.ID = fmt.Sprintf("op-%d", item.Index)
		}
		if imported {
			item.Status = "Pending"
			item.Decision = "pending"
		}
		if !imported {
			if old, ok := prev[item.ID]; ok && contentChanged(old, *item) {
				destID, newName := destOf(*item, a.snap)
				op := toOp(old)
				targets := op.TargetIDs
				if len(item.TargetIDs) > 0 {
					targets = item.TargetIDs
				}
				op = planner.ReviseOperation(op, actionOf(*item), targets, destID, newName)
				item.Revision = op.Revision
				item.Status = "Pending"
				item.Decision = "pending"
				item.DestinationParentID = destID
				item.NewName = newName
				item.Action = string(op.Action)
			}
		}
		if item.Revision < 1 {
			item.Revision = 1
		}
	}
	plan := planner.Plan{ID: req.PlanID, SnapshotID: a.snap.ID}
	for _, item := range req.Items {
		plan.Operations = append(plan.Operations, toOp(item))
	}
	_, findings := planner.PreviewPlan(a.snap.Planner(), plan)
	blocked := map[string]bool{}
	for _, f := range findings {
		if f.Code == "unresolved_conflict" && f.OperationID != "" {
			blocked[f.OperationID] = true
		}
	}
	for i := range req.Items {
		if blocked[req.Items[i].ID] {
			req.Items[i].Block = true
		}
	}
	return req, findings
}

func reviewItems(snap *scanner.Snapshot, plan planner.Plan, findings []planner.Finding) []storage.ReviewItem {
	byID := map[string]scanner.Node{}
	for _, n := range snap.Nodes {
		byID[n.ID] = n
	}
	blocked := map[string]bool{}
	for _, f := range findings {
		if f.Code == "unresolved_conflict" && f.OperationID != "" {
			blocked[f.OperationID] = true
		}
	}
	created := map[string]string{}
	out := []storage.ReviewItem{}
	push := func(op planner.Operation, from, to, typ string, targets, files []string) {
		rev := op.Revision
		if rev < 1 {
			rev = 1
		}
		why := "Imported proposal · Review before approving."
		if op.Reason != "" {
			why = op.Reason
		}
		if op.Risk != "" {
			why += " · Suggested risk: " + op.Risk
		}
		out = append(out, storage.ReviewItem{
			ID: op.ID, Index: len(out), From: from, To: to, Type: typ, Original: typ, Files: files,
			Block: blocked[op.ID], Status: "Pending", Decision: "pending",
			Why: why, Revision: rev, Action: string(op.Action),
			TargetIDs: targets, DestinationParentID: op.DestinationParentID, NewName: op.NewName, Choices: op.Choices,
		})
	}
	for _, op := range plan.Operations {
		destPath := ""
		if n, ok := byID[op.DestinationParentID]; ok {
			destPath = n.Path
		} else {
			destPath = created[op.DestinationParentID]
		}
		if op.Action == planner.Create {
			to := joinPath(destPath, op.NewName)
			if len(op.TargetIDs) > 0 {
				created[op.TargetIDs[0]] = to
			}
			push(op, to, to, "New", append([]string(nil), op.TargetIDs...), nil)
			continue
		}
		if op.Action == planner.MoveSelection {
			from, files := "", []string{}
			for i, tid := range op.TargetIDs {
				n := byID[tid]
				if i == 0 {
					from = n.Path
				}
				files = append(files, descendantFiles(snap, n.Path)...)
			}
			push(op, from, destPath, "Move", append([]string(nil), op.TargetIDs...), files)
			continue
		}
		if len(op.TargetIDs) == 0 {
			continue
		}
		n := byID[op.TargetIDs[0]]
		from := n.Path
		name := n.Name
		if op.NewName != "" {
			name = op.NewName
		}
		to, typ := joinPath(destPath, name), "Move"
		switch op.Action {
		case planner.Rename:
			parent := ""
			if p, ok := byID[n.ParentID]; ok {
				parent = p.Path
			}
			to, typ = joinPath(parent, name), "Rename"
		case planner.Merge:
			to, typ = destPath, "Merge"
		case planner.Archive:
			typ = "Archive"
		}
		push(op, from, to, typ, append([]string(nil), op.TargetIDs...), descendantFiles(snap, from))
	}
	return out
}

func joinPath(parent, name string) string {
	if parent == "" {
		return name
	}
	if name == "" {
		return parent
	}
	return parent + "/" + name
}

func descendantFiles(snap *scanner.Snapshot, parent string) []string {
	prefix := strings.ToLower(parent) + "/"
	cut := len(parent) + 1
	out := []string{}
	for _, n := range snap.Nodes {
		if n.Kind == "file" && strings.HasPrefix(strings.ToLower(n.Path), prefix) {
			out = append(out, n.Path[cut:])
		}
	}
	return out
}

func resolveIDs(item *storage.ReviewItem, snap *scanner.Snapshot) {
	if item == nil || snap == nil {
		return
	}
	byPath := make(map[string]scanner.Node, len(snap.Nodes))
	for _, n := range snap.Nodes {
		byPath[strings.ToLower(n.Path)] = n
	}
	if len(item.TargetIDs) == 0 {
		if n, ok := byPath[strings.ToLower(item.From)]; ok {
			item.TargetIDs = []string{n.ID}
		}
	}
	if item.DestinationParentID == "" && item.To != "" {
		destID, name := destOf(*item, snap)
		item.DestinationParentID = destID
		if item.NewName == "" {
			item.NewName = name
		}
	}
}

func destOf(item storage.ReviewItem, snap *scanner.Snapshot) (string, string) {
	name := item.NewName
	if name == "" {
		if i := strings.LastIndex(item.To, "/"); i >= 0 {
			name = item.To[i+1:]
		} else {
			name = item.To
		}
	}
	if item.DestinationParentID != "" {
		return item.DestinationParentID, name
	}
	if snap == nil {
		return "", name
	}
	parent := item.To
	if !strings.EqualFold(item.Type, "Merge") {
		if i := strings.LastIndex(item.To, "/"); i >= 0 {
			parent = item.To[:i]
		}
	}
	for _, n := range snap.Nodes {
		if strings.EqualFold(n.Path, parent) {
			return n.ID, name
		}
	}
	return "", name
}

func actionOf(item storage.ReviewItem) planner.Action {
	if item.Type == "Merge" {
		return planner.Merge
	}
	if item.Action != "" {
		return planner.Action(item.Action)
	}
	switch item.Type {
	case "New":
		return planner.Create
	case "Merge":
		return planner.Merge
	case "Archive":
		return planner.Archive
	case "Rename":
		return planner.Rename
	default:
		return planner.Move
	}
}

func toOp(item storage.ReviewItem) planner.Operation {
	dec := planner.Decision(item.Decision)
	if dec == "" {
		switch item.Status {
		case "Approved":
			dec = planner.Approved
		case "Excluded":
			dec = planner.Rejected
		case "Revision":
			dec = planner.ChangesRequested
		default:
			dec = planner.Pending
		}
	}
	rev := item.Revision
	if rev < 1 {
		rev = 1
	}
	return planner.Operation{
		ID:                  item.ID,
		Action:              actionOf(item),
		TargetIDs:           append([]string(nil), item.TargetIDs...),
		DestinationParentID: item.DestinationParentID,
		NewName:             item.NewName,
		Choices:             mapChoices(item),
		Decision:            dec,
		Revision:            rev,
	}
}

func mapChoices(item storage.ReviewItem) map[string]string {
	if len(item.Choices) == 0 {
		return item.Choices
	}
	out := make(map[string]string, len(item.Choices))
	for k, v := range item.Choices {
		if i, err := strconv.Atoi(k); err == nil && i >= 0 && i < len(item.Files) {
			out[item.Files[i]] = v
			continue
		}
		out[k] = v
	}
	return out
}

func contentChanged(a, b storage.ReviewItem) bool {
	return a.To != b.To || a.From != b.From || a.Type != b.Type || !sameChoices(a.Choices, b.Choices)
}

func sameChoices(a, b map[string]string) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

type proposedNode struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId,omitempty"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
}

func projectProposed(snap *scanner.Snapshot, rev *storage.Review) []proposedNode {
	if snap == nil || rev == nil {
		return nil
	}
	plan := planner.Plan{ID: rev.PlanID, SnapshotID: snap.ID}
	for _, item := range rev.Items {
		plan.Operations = append(plan.Operations, toOp(item))
	}
	nodes, _ := planner.ProposedTree(snap.Planner(), plan)
	byID := make(map[string]planner.Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	out := make([]proposedNode, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, proposedNode{
			ID:       n.ID,
			ParentID: n.ParentID,
			Name:     n.Name,
			Kind:     string(n.Kind),
			Path:     proposedPath(byID, n.ID),
		})
	}
	return out
}

func proposedPath(byID map[string]planner.Node, id string) string {
	names := []string{}
	seen := map[string]bool{}
	for id != "" {
		if seen[id] {
			break
		}
		seen[id] = true
		n, ok := byID[id]
		if !ok {
			break
		}
		names = append(names, n.Name)
		id = n.ParentID
	}
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}
	return strings.Join(names, "/")
}

func snapshotRoots(snap *scanner.Snapshot) []scanner.RootRef {
	if snap == nil {
		return nil
	}
	if len(snap.Roots) > 0 {
		return snap.Roots
	}
	if snap.Root == "" {
		return nil
	}
	return []scanner.RootRef{{Path: snap.Root, Name: filepath.Base(snap.Root)}}
}

func snapshotName(snap *scanner.Snapshot) string {
	roots := snapshotRoots(snap)
	if len(roots) < 2 {
		return filepath.Base(snap.Root)
	}
	names := make([]string, len(roots))
	for i, r := range roots {
		names[i] = r.Name
	}
	return strings.Join(names, " · ")
}

func commonParent(roots []scanner.RootRef) string {
	if len(roots) == 0 {
		return ""
	}
	parent := filepath.Dir(roots[0].Path)
	for _, r := range roots[1:] {
		if !strings.EqualFold(filepath.Dir(r.Path), parent) {
			return ""
		}
	}
	return displayPrefix(roots[0].Path)
}

func displayPrefix(root string) string {
	parent := filepath.Dir(root)
	if parent == root || parent == "." {
		return ""
	}
	vol := filepath.VolumeName(root)
	trim := strings.TrimRight(root, `\/`)
	if vol != "" && strings.EqualFold(trim, vol) {
		return ""
	}
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		return ""
	}
	return parent
}

func (a *API) getActivity(w http.ResponseWriter, r *http.Request) {
	if a.store == nil {
		writeErr(w, http.StatusServiceUnavailable, "no_store", "Persistence is unavailable.")
		return
	}
	a.mu.Lock()
	planID, snapID := "", ""
	if a.review != nil {
		planID = a.review.PlanID
	}
	if a.snap != nil {
		snapID = a.snap.ID
	}
	store := a.store
	a.mu.Unlock()
	audit, err := store.LoadAudit(planID)
	if err != nil {
		a.Log.Error("activity", "err", err)
		writeErr(w, http.StatusInternalServerError, "activity_failed", "Could not load activity.")
		return
	}
	audit.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
	audit.SnapshotID = snapID
	audit.ExecutionEnabled = executor.Enabled
	writeJSON(w, http.StatusOK, audit)
}

func (a *API) getPreflight(w http.ResponseWriter, r *http.Request) {
	in, err := a.runInput()
	if err != nil {
		writeSessionErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, executor.Preflight(r.Context(), in))
}

func (a *API) getDryRun(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"running":          a.run.Running,
		"done":             a.run.Done,
		"total":            a.run.Total,
		"current":          a.run.Current,
		"error":            a.run.Err,
		"executionEnabled": executor.Enabled,
		"summary":          a.lastRun,
	})
}

func (a *API) postDryRun(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	if a.scan.Running || a.run.Running {
		a.mu.Unlock()
		writeErr(w, http.StatusConflict, "run_running", "A scan or dry-run is already running.")
		return
	}
	in, err := a.runInputLocked()
	if err != nil {
		a.mu.Unlock()
		writeSessionErr(w, err)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.run = runState{Running: true, Total: len(in.Plan.Operations)}
	a.lastRun = nil
	a.mu.Unlock()
	go a.runDry(ctx, in)
	writeJSON(w, http.StatusAccepted, a.status())
}

func (a *API) runDry(ctx context.Context, in executor.Input) {
	sum := executor.DryRun(ctx, in, func(done, total int, current string) {
		a.mu.Lock()
		a.run.Done = done
		a.run.Total = total
		a.run.Current = current
		a.mu.Unlock()
	})
	if a.store != nil {
		rows := make([]storage.HistoryRow, 0, len(sum.Steps))
		for _, st := range sum.Steps {
			payload, err := json.Marshal(st)
			if err != nil {
				continue
			}
			rows = append(rows, storage.HistoryRow{PlanID: in.Plan.ID, OperationID: st.OperationID, Status: st.Status, Payload: payload})
		}
		if err := a.store.AppendHistory(rows); err != nil {
			a.Log.Error("journal", "err", err)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.run.Running = false
	a.cancel = nil
	a.lastRun = &sum
	if ctx.Err() != nil {
		a.run.Err = ctx.Err().Error()
	}
}

func (a *API) runInput() (executor.Input, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runInputLocked()
}

func (a *API) runInputLocked() (executor.Input, error) {
	if a.snap == nil {
		return executor.Input{}, errNoSnapshot
	}
	if a.review == nil || a.review.PlanID == "" {
		return executor.Input{}, errNoPlan
	}
	rev := *a.review
	if a.store != nil {
		loaded, err := a.store.LoadReview(a.review.PlanID)
		if err != nil {
			return executor.Input{}, err
		}
		rev = loaded
		a.review = &loaded
	}
	plan := planner.Plan{ID: rev.PlanID, SnapshotID: a.snap.ID}
	for _, item := range rev.Items {
		plan.Operations = append(plan.Operations, toOp(item))
	}
	snap := *a.snap
	snap.Nodes = append([]scanner.Node(nil), a.snap.Nodes...)
	return executor.Input{Root: snap.Root, Snapshot: snap, Plan: plan}, nil
}

var (
	errNoSnapshot = fmt.Errorf("no_snapshot")
	errNoPlan     = fmt.Errorf("no_plan")
)

func writeSessionErr(w http.ResponseWriter, err error) {
	switch err {
	case errNoSnapshot:
		writeErr(w, http.StatusNotFound, "no_snapshot", "Scan a directory first.")
	case errNoPlan:
		writeErr(w, http.StatusNotFound, "no_plan", "Import or save a plan first.")
	default:
		writeErr(w, http.StatusInternalServerError, "preflight_failed", err.Error())
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, kind, message string) {
	writeJSON(w, code, map[string]any{
		"error": map[string]string{"code": kind, "message": message},
	})
}

func writePlanErr(w http.ResponseWriter, findings []planner.Finding) {
	msg := "Plan failed validation."
	if len(findings) > 0 {
		f := findings[0]
		msg = f.Message
		if f.OperationID != "" {
			msg = f.OperationID + " · " + f.Message
		}
		if f.Hint != "" {
			msg += " " + f.Hint
		}
	}
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"error":    map[string]string{"code": "invalid_plan", "message": msg},
		"findings": findings,
	})
}

// Only snapshot IDs are accepted. This endpoint cannot move or remove files.
func (a *API) postDuplicates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SnapshotID string   `json:"snapshotId"`
		Scope      []string `json:"scope"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil || len(req.Scope) == 0 {
		writeErr(w, 400, "scope", "Select files from a current scan.")
		return
	}
	a.mu.Lock()
	s := a.snap
	a.mu.Unlock()
	if s == nil || s.ID != req.SnapshotID {
		writeErr(w, 409, "snapshot", "Scan changed. Check again.")
		return
	}
	report, err := scanner.CheckDuplicates(r.Context(), s, req.Scope)
	if err != nil {
		writeErr(w, 400, "comparison", "Local comparison interrupted or folder unavailable.")
		return
	}
	a.mu.Lock()
	current := a.snap == s
	a.mu.Unlock()
	if !current {
		writeErr(w, 409, "snapshot", "Scan changed. Check again.")
		return
	}
	writeJSON(w, 200, report)
}
