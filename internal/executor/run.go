// Package executor validates approved operations and records dry-run journals.
// It never mutates the workspace. Live writes are not on this path.
package executor

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/Graphixa/DirectoryDoctor/internal/planner"
	"github.com/Graphixa/DirectoryDoctor/internal/scanner"
)

// Enabled is hardcoded off. The /api surface must not grow a live-write switch.
const Enabled = false

type Input struct {
	Root     string
	Snapshot scanner.Snapshot
	Plan     planner.Plan
}

type Check struct {
	OperationID string `json:"operationId,omitempty"`
	Severity    string `json:"severity"`
	Code        string `json:"code"`
	Message     string `json:"message"`
}

type Step struct {
	OperationID string `json:"operationId"`
	Action      string `json:"action"`
	Original    string `json:"original"`
	Resulting   string `json:"resulting"`
	Status      string `json:"status"`
	Risk        string `json:"risk,omitempty"`
	Message     string `json:"message,omitempty"`
}

type Summary struct {
	OK               bool    `json:"ok"`
	DryRun           bool    `json:"dryRun"`
	ExecutionEnabled bool    `json:"executionEnabled"`
	PlanID           string  `json:"planId,omitempty"`
	SnapshotID       string  `json:"snapshotId,omitempty"`
	Checks           []Check `json:"checks,omitempty"`
	Steps            []Step  `json:"steps,omitempty"`
	Runnable         int     `json:"runnable"`
	Blocked          int     `json:"blocked"`
	HighRisk         int     `json:"highRisk,omitempty"`
}

type ProgressFunc func(done, total int, current string)

func Preflight(ctx context.Context, in Input) Summary {
	s := evaluate(ctx, in, nil)
	s.DryRun = false
	return s
}

func DryRun(ctx context.Context, in Input, progress ProgressFunc) Summary {
	s := evaluate(ctx, in, progress)
	s.DryRun = true
	return s
}

func evaluate(ctx context.Context, in Input, progress ProgressFunc) Summary {
	sum := Summary{ExecutionEnabled: Enabled, PlanID: in.Plan.ID, SnapshotID: in.Snapshot.ID}
	approved := make([]planner.Operation, 0, len(in.Plan.Operations))
	for _, op := range in.Plan.Operations {
		if op.Decision == planner.Approved {
			approved = append(approved, op)
		}
	}
	sum.Runnable = len(approved)
	folders := map[string]bool{}
	byID := map[string]scanner.Node{}
	rootPath := filepath.Base(in.Root)
	for _, n := range in.Snapshot.Nodes {
		byID[n.ID] = n
		if n.Kind == "folder" {
			folders[n.ID] = true
		}
		if n.ParentID == "" {
			rootPath = n.Path
		}
	}
	ordered := order(approved, folders)
	runPlan := in.Plan
	runPlan.Operations = approved
	_, findings := planner.PreviewPlan(in.Snapshot.Planner(), runPlan)
	blocked := map[string]bool{}
	for _, f := range findings {
		sev := "error"
		if f.Severity == planner.Warning {
			sev = "warning"
		}
		sum.Checks = append(sum.Checks, Check{OperationID: f.OperationID, Severity: sev, Code: f.Code, Message: f.Message})
		if f.Severity != planner.Warning && f.OperationID != "" {
			blocked[f.OperationID] = true
		}
	}

	virtual := map[string]bool{}
	absByID := map[string]string{}
	for id, n := range byID {
		absByID[id] = nodeAbs(in, n, rootPath)
		virtual[id] = true
	}

	// ponytail: skip free-space probe; GetDiskFreeSpaceEx if summaries start lying on full volumes.
	halt := ""
	for i, op := range ordered {
		if progress != nil {
			progress(i, len(ordered), op.ID)
		}
		orig, result := paths(op, byID, absByID, rootPath, in)
		st := Step{OperationID: op.ID, Action: string(op.Action), Original: orig, Resulting: result, Status: "ok"}
		switch {
		case ctx.Err() != nil:
			st.Status, st.Message = "cancelled", "dry-run cancelled"
			halt = st.Message
			sum.Steps = append(sum.Steps, st)
			for _, rest := range ordered[i+1:] {
				o, r := paths(rest, byID, absByID, rootPath, in)
				sum.Steps = append(sum.Steps, Step{OperationID: rest.ID, Action: string(rest.Action), Original: o, Resulting: r, Status: "cancelled", Message: halt})
			}
			goto done
		case halt != "":
			st.Status, st.Message = "blocked", halt
		case blocked[op.ID]:
			st.Status, st.Message = "failed", findingMsg(findings, op.ID)
			halt = "earlier operation did not pass preflight"
		default:
			if code, msg := live(op, byID, absByID, virtual); code != "" {
				sum.Checks = append(sum.Checks, Check{OperationID: op.ID, Severity: "error", Code: code, Message: msg})
				st.Status, st.Message = "failed", msg
				halt = "earlier operation did not pass preflight"
				break
			}
			srcAbs, destAbs := moveAbs(op, absByID)
			if srcAbs != "" && destAbs != "" && crossVolume(srcAbs, destAbs) {
				st.Risk = "high"
				st.Message = "cross-volume · copy + verify + remove"
				sum.HighRisk++
				sum.Checks = append(sum.Checks, Check{OperationID: op.ID, Severity: "warning", Code: "cross_volume", Message: st.Message})
			}
			if op.Action == planner.Create && len(op.TargetIDs) > 0 {
				virtual[op.TargetIDs[0]] = true
				absByID[op.TargetIDs[0]] = joinAbs(destParent(op, byID, absByID), op.NewName)
			}
		}
		sum.Steps = append(sum.Steps, st)
	}
done:
	if progress != nil {
		progress(len(sum.Steps), len(ordered), "")
	}
	for _, st := range sum.Steps {
		if st.Status != "ok" {
			sum.Blocked++
		}
	}
	sum.OK = sum.Blocked == 0
	for _, c := range sum.Checks {
		if c.Severity == "error" {
			sum.OK = false
			break
		}
	}
	return sum
}

func findingMsg(findings []planner.Finding, id string) string {
	for _, f := range findings {
		if f.OperationID == id && f.Severity != planner.Warning {
			return f.Message
		}
	}
	return "operation blocked"
}

func order(ops []planner.Operation, folders map[string]bool) []planner.Operation {
	ready := map[string]bool{}
	for id, ok := range folders {
		ready[id] = ok
	}
	remaining := append([]planner.Operation(nil), ops...)
	out := make([]planner.Operation, 0, len(ops))
	progress := true
	for progress {
		progress = false
		next := make([]planner.Operation, 0, len(remaining))
		for _, op := range remaining {
			if op.Action == planner.Create && ready[op.DestinationParentID] {
				out = append(out, op)
				if len(op.TargetIDs) > 0 {
					ready[op.TargetIDs[0]] = true
				}
				progress = true
				continue
			}
			next = append(next, op)
		}
		remaining = next
	}
	return append(out, remaining...)
}

func live(op planner.Operation, byID map[string]scanner.Node, absByID map[string]string, virtual map[string]bool) (string, string) {
	if op.Action != planner.Create {
		for _, id := range op.TargetIDs {
			n, ok := byID[id]
			if !ok {
				return "missing_target", "target is not in the snapshot"
			}
			abs := absByID[id]
			info, err := os.Lstat(abs)
			if err != nil {
				if os.IsNotExist(err) {
					return "missing_source", "source no longer exists"
				}
				return "inaccessible", err.Error()
			}
			if n.Revision != "" && scanner.RevisionOf(info) != n.Revision {
				return "stale_source", "source changed since the snapshot"
			}
			if strings.HasPrefix(n.ID, "f:") {
				if liveID := scanner.FileID(abs); liveID != "" && liveID != n.ID {
					return "identity_changed", "source identity does not match the snapshot"
				}
			}
		}
	}
	parent := destParent(op, byID, absByID)
	if parent == "" {
		return "invalid_destination", "destination parent is unknown"
	}
	onDisk := true
	if _, err := os.Lstat(parent); err != nil {
		onDisk = false
		if !virtual[destParentID(op, byID)] {
			if os.IsNotExist(err) {
				return "invalid_destination", "destination is not available"
			}
			return "inaccessible", err.Error()
		}
	}
	if onDisk {
		f, err := os.Open(parent)
		if err != nil {
			return "inaccessible", err.Error()
		}
		_ = f.Close()
	}
	if op.Action == planner.Merge {
		if !onDisk {
			return "invalid_destination", "destination is not available"
		}
		return "", ""
	}
	leaf := joinAbs(parent, resultName(op, byID))
	if leaf != parent {
		if _, err := os.Lstat(leaf); err == nil {
			return "name_collision", "destination already exists"
		}
	}
	return "", ""
}

func destParentID(op planner.Operation, byID map[string]scanner.Node) string {
	if op.Action == planner.Rename && len(op.TargetIDs) > 0 {
		return byID[op.TargetIDs[0]].ParentID
	}
	return op.DestinationParentID
}

func destParent(op planner.Operation, byID map[string]scanner.Node, absByID map[string]string) string {
	id := destParentID(op, byID)
	if abs, ok := absByID[id]; ok && abs != "" {
		return abs
	}
	if op.Action == planner.Rename && len(op.TargetIDs) > 0 {
		if abs := absByID[op.TargetIDs[0]]; abs != "" {
			return filepath.Dir(abs)
		}
	}
	return ""
}

func resultName(op planner.Operation, byID map[string]scanner.Node) string {
	if op.Action == planner.Merge {
		return ""
	}
	if op.NewName != "" {
		return op.NewName
	}
	if len(op.TargetIDs) == 1 {
		return byID[op.TargetIDs[0]].Name
	}
	return ""
}

func moveAbs(op planner.Operation, absByID map[string]string) (src, dest string) {
	if len(op.TargetIDs) > 0 {
		src = absByID[op.TargetIDs[0]]
	}
	if op.Action == planner.Rename && src != "" {
		return src, filepath.Dir(src)
	}
	return src, absByID[op.DestinationParentID]
}

func paths(op planner.Operation, byID map[string]scanner.Node, absByID map[string]string, rootPath string, in Input) (orig, result string) {
	if op.Action == planner.Create {
		return "", relPath(in, joinAbs(destParent(op, byID, absByID), op.NewName), rootPath)
	}
	if len(op.TargetIDs) > 0 {
		orig = byID[op.TargetIDs[0]].Path
	}
	parent := destParent(op, byID, absByID)
	if op.Action == planner.Merge {
		if n, ok := byID[op.DestinationParentID]; ok {
			return orig, n.Path
		}
		return orig, relPath(in, parent, rootPath)
	}
	name := resultName(op, byID)
	if name == "" {
		return orig, relPath(in, parent, rootPath)
	}
	return orig, relPath(in, joinAbs(parent, name), rootPath)
}

func nodeAbs(in Input, n scanner.Node, rootPath string) string {
	if len(in.Snapshot.Roots) > 0 {
		first, rest, _ := strings.Cut(n.Path, "/")
		for _, r := range in.Snapshot.Roots {
			if strings.EqualFold(r.Name, first) {
				if rest == "" {
					return r.Path
				}
				return filepath.Join(r.Path, filepath.FromSlash(rest))
			}
		}
	}
	root := in.Root
	if n.Path == "" || n.Path == rootPath {
		return root
	}
	rel := n.Path
	if strings.HasPrefix(rel, rootPath+"/") {
		rel = rel[len(rootPath)+1:]
	}
	return filepath.Join(root, filepath.FromSlash(rel))
}

func joinAbs(parent, name string) string {
	if name == "" {
		return parent
	}
	return filepath.Join(parent, name)
}

func relPath(in Input, abs, rootPath string) string {
	if abs == "" {
		return ""
	}
	if len(in.Snapshot.Roots) > 0 {
		best, bestLen := "", -1
		clean := filepath.Clean(abs)
		for _, r := range in.Snapshot.Roots {
			root := filepath.Clean(r.Path)
			if strings.EqualFold(clean, root) {
				if len(root) > bestLen {
					best, bestLen = r.Name, len(root)
				}
				continue
			}
			rel, err := filepath.Rel(root, clean)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			if len(root) > bestLen {
				best, bestLen = r.Name+"/"+filepath.ToSlash(rel), len(root)
			}
		}
		if best != "" {
			return best
		}
	}
	root := in.Root
	rel, err := filepath.Rel(filepath.Dir(root), abs)
	if err != nil {
		return filepath.ToSlash(abs)
	}
	out := filepath.ToSlash(rel)
	if out == "." {
		return rootPath
	}
	return out
}

func crossVolume(a, b string) bool {
	va, vb := filepath.VolumeName(a), filepath.VolumeName(b)
	if va == "" && vb == "" {
		// ponytail: skip unix st_dev; add if dry-run summaries start spanning mounts.
		return false
	}
	return !strings.EqualFold(va, vb)
}
