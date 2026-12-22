// Package planner describes immutable filesystem snapshots and proposed changes.
// It deliberately contains no filesystem mutation functions.
package planner

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

type NodeKind string

const (
	Folder NodeKind = "folder"
	File   NodeKind = "file"
)

type Node struct {
	ID       string   `json:"id"`
	ParentID string   `json:"parentId,omitempty"`
	Name     string   `json:"name"`
	Kind     NodeKind `json:"kind"`
	Provider string   `json:"provider"`
	Revision string   `json:"revision,omitempty"`
}

type Snapshot struct {
	ID    string `json:"id"`
	Nodes []Node `json:"nodes"`
}

type Action string

const (
	Move          Action = "move"
	Rename        Action = "rename"
	Archive       Action = "archive"
	MoveSelection Action = "move_selection"
)

type Decision string

const (
	Pending          Decision = "pending"
	Approved         Decision = "approved"
	Rejected         Decision = "rejected"
	ChangesRequested Decision = "changes_requested"
)

type Operation struct {
	ID     string `json:"id"`
	Action Action `json:"action"`
	// TargetIDs contains one ID for move, rename, and archive.
	// For move_selection, it contains the explicitly selected children/files.
	TargetIDs           []string          `json:"targetIds"`
	DestinationParentID string            `json:"destinationParentId,omitempty"`
	NewName             string            `json:"newName,omitempty"`
	ExpectedRevisions   map[string]string `json:"expectedRevisions,omitempty"`
	Decision            Decision          `json:"decision"`
	// A revision to this operation invalidates any previously recorded approval.
	Revision int `json:"revision"`
}

type Plan struct {
	ID         string      `json:"id"`
	SnapshotID string      `json:"snapshotId"`
	Operations []Operation `json:"operations"`
}

type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

type Finding struct {
	OperationID string   `json:"operationId,omitempty"`
	Severity    Severity `json:"severity"`
	Code        string   `json:"code"`
	Message     string   `json:"message"`
}

type Preview struct {
	OperationID string   `json:"operationId"`
	Action      Action   `json:"action"`
	Sources     []string `json:"sources"`
	Destination string   `json:"destination"`
	// A folder move counts the folder plus every descendant, without creating
	// independent operations for the descendants.
	AffectedNodes int      `json:"affectedNodes"`
	Decision      Decision `json:"decision"`
}

type indexed struct {
	byID     map[string]Node
	children map[string][]Node
}

func index(s Snapshot) (indexed, error) {
	idx := indexed{byID: map[string]Node{}, children: map[string][]Node{}}
	for _, n := range s.Nodes {
		if n.ID == "" || n.Name == "" {
			return idx, errors.New("node ID and name are required")
		}
		if strings.ContainsAny(n.Name, `/\\`) || n.Name == "." || n.Name == ".." {
			return idx, fmt.Errorf("invalid node name %q", n.Name)
		}
		if n.Kind != Folder && n.Kind != File {
			return idx, fmt.Errorf("invalid kind for %q", n.ID)
		}
		if _, exists := idx.byID[n.ID]; exists {
			return idx, fmt.Errorf("duplicate node ID %q", n.ID)
		}
		idx.byID[n.ID] = n
		idx.children[n.ParentID] = append(idx.children[n.ParentID], n)
	}
	for _, n := range s.Nodes {
		if n.ParentID == "" {
			continue
		}
		p, ok := idx.byID[n.ParentID]
		if !ok {
			return idx, fmt.Errorf("missing parent for %q", n.ID)
		}
		if p.Kind != Folder {
			return idx, fmt.Errorf("non-folder parent of %q", n.ID)
		}
		if p.Provider != n.Provider {
			return idx, fmt.Errorf("cross-provider parent of %q", n.ID)
		}
		seen := map[string]bool{n.ID: true}
		cur := n
		for cur.ParentID != "" {
			if seen[cur.ParentID] {
				return idx, fmt.Errorf("parent cycle at %q", n.ID)
			}
			seen[cur.ParentID] = true
			cur = idx.byID[cur.ParentID]
		}
	}
	return idx, nil
}

func (idx indexed) path(id string) string {
	names := []string{}
	for id != "" {
		n := idx.byID[id]
		names = append(names, n.Name)
		id = n.ParentID
	}
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}
	return strings.Join(names, "/")
}

func (idx indexed) under(ancestor, candidate string) bool {
	for candidate != "" {
		if ancestor == candidate {
			return true
		}
		candidate = idx.byID[candidate].ParentID
	}
	return false
}

func (idx indexed) countSubtree(id string) int {
	count := 1
	for _, child := range idx.children[id] {
		count += idx.countSubtree(child.ID)
	}
	return count
}

// PreviewPlan is read-only: it validates inputs and produces visual-review data.
// It does not mutate the snapshot, disk, cloud or plan.
func PreviewPlan(s Snapshot, p Plan) ([]Preview, []Finding) {
	result := []Preview{}
	findings := []Finding{}
	if s.ID == "" || p.SnapshotID != s.ID {
		return result, []Finding{{Severity: Error, Code: "snapshot_mismatch", Message: "plan must refer to this snapshot"}}
	}
	idx, err := index(s)
	if err != nil {
		return result, []Finding{{Severity: Error, Code: "invalid_snapshot", Message: err.Error()}}
	}
	ids := map[string]bool{}
	touched := map[string]string{}
	for _, op := range p.Operations {
		if op.ID == "" || ids[op.ID] {
			findings = append(findings, Finding{op.ID, Error, "duplicate_operation", "operation ID missing or duplicated"})
			continue
		}
		ids[op.ID] = true
		valid := true
		issue := func(code, msg string) { findings = append(findings, Finding{op.ID, Error, code, msg}); valid = false }
		if op.Revision < 1 {
			issue("invalid_revision", "operation revision must be positive")
		}
		if op.Decision != "" && op.Decision != Pending && op.Decision != Approved && op.Decision != Rejected && op.Decision != ChangesRequested {
			issue("invalid_decision", "unknown review decision")
		}
		switch op.Action {
		case Move, Rename, Archive, MoveSelection:
		default:
			issue("unknown_action", "action has no preview support")
		}
		if len(op.TargetIDs) == 0 {
			issue("missing_targets", "operation requires a target")
		}
		if op.Action != MoveSelection && len(op.TargetIDs) != 1 {
			issue("target_count", "operation requires exactly one target")
		}
		if op.Action == Rename && (op.NewName == "" || strings.ContainsAny(op.NewName, `/\`) || op.NewName == "." || op.NewName == "..") {
			issue("invalid_name", "rename requires a single valid name")
		}
		if (op.Action == Move || op.Action == Archive || op.Action == MoveSelection) && op.DestinationParentID == "" {
			issue("missing_destination", "operation requires a destination folder")
		}
		destination := idx.byID[op.DestinationParentID]
		if op.Action != Rename && destination.Kind != Folder {
			issue("invalid_destination", "destination must exist and be a folder")
		}
		sourcePaths := []string{}
		affected := 0
		seenTargets := map[string]bool{}
		for _, id := range op.TargetIDs {
			if seenTargets[id] {
				issue("duplicate_target", "target repeated in operation")
				continue
			}
			seenTargets[id] = true
			n, ok := idx.byID[id]
			if !ok {
				issue("missing_target", fmt.Sprintf("target %q does not exist", id))
				continue
			}
			if op.Action != Rename && n.Provider != destination.Provider {
				issue("cross_provider", "cross-provider moves require an explicit copy/verify/delete plan")
			}
			if op.Action != Rename && idx.under(id, op.DestinationParentID) {
				issue("cycle", "cannot move a folder into itself or a descendant")
			}
			if previous, exists := touched[id]; exists {
				issue("conflicting_operation", "target also changed by "+previous)
			} else {
				touched[id] = op.ID
			}
			if expected, exists := op.ExpectedRevisions[id]; exists && expected != n.Revision {
				issue("stale_source", "source revision differs from approved snapshot")
			}
			sourcePaths = append(sourcePaths, idx.path(id))
			affected += idx.countSubtree(id)
		}
		if op.Action == MoveSelection {
			for i := range op.TargetIDs {
				for j := range op.TargetIDs {
					if i != j && idx.under(op.TargetIDs[i], op.TargetIDs[j]) {
						issue("nested_selection", "selection includes ancestor and descendant; choose only highest-level targets")
					}
				}
			}
		}
		if valid {
			dest := ""
			if op.Action == Rename {
				n := idx.byID[op.TargetIDs[0]]
				dest = idx.path(n.ParentID) + "/" + op.NewName
			} else {
				dest = idx.path(op.DestinationParentID)
				if len(op.TargetIDs) == 1 {
					dest += "/" + idx.byID[op.TargetIDs[0]].Name
				}
			}
			result = append(result, Preview{OperationID: op.ID, Action: op.Action, Sources: sourcePaths, Destination: strings.TrimPrefix(dest, "/"), AffectedNodes: affected, Decision: op.Decision})
		}
	}
	// Stable visual ordering irrespective of map iteration.
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].OperationID < findings[j].OperationID })
	return result, findings
}

// ReviseOperation resets approval whenever its content changes. An executor may
// only honour approvals for the latest persisted operation revision.
func ReviseOperation(op Operation, newAction Action, newTargets []string, destinationID, newName string) Operation {
	op.Action = newAction
	op.TargetIDs = append([]string(nil), newTargets...)
	op.DestinationParentID = destinationID
	op.NewName = newName
	op.Revision++
	op.Decision = Pending
	return op
}
