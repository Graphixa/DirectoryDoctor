// Package planner describes immutable filesystem snapshots and proposed changes.
// It deliberately contains no filesystem mutation functions.
package planner

import (
	"errors"
	"fmt"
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
	Create        Action = "create"
	Merge         Action = "merge"
)

// Merge conflict choices. There is no overwrite option.
const (
	KeepBoth = "both"
	Leave    = "leave"
	Skip     = "skip"
)

type Decision string

const (
	Pending          Decision = "pending"
	Approved         Decision = "approved"
	Rejected         Decision = "rejected"
	ChangesRequested Decision = "changes_requested"
)

type Operation struct {
	Reason    string   `json:"reason,omitempty"`
	Risk      string   `json:"risk,omitempty"`
	DependsOn []string `json:"dependsOn,omitempty"`
	ID        string   `json:"id"`
	Action    Action   `json:"action"`
	// TargetIDs is one snapshot ID for move, rename, archive, and merge.
	// Create uses one new folder ID that is not in the snapshot.
	// move_selection lists explicitly selected children; no ancestor+descendant pairs.
	TargetIDs           []string          `json:"targetIds"`
	DestinationParentID string            `json:"destinationParentId,omitempty"`
	NewName             string            `json:"newName,omitempty"`
	ExpectedRevisions   map[string]string `json:"expectedRevisions,omitempty"`
	// Choices maps an incoming relative path to both/leave/skip. Unresolved collisions block the merge.
	Choices  map[string]string `json:"choices,omitempty"`
	Decision Decision          `json:"decision"`
	// A revision to this operation invalidates any previously recorded approval.
	Revision int `json:"revision"`
}

type Plan struct {
	SchemaVersion string      `json:"schemaVersion,omitempty"`
	ID            string      `json:"id"`
	SnapshotID    string      `json:"snapshotId"`
	Operations    []Operation `json:"operations"`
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
	Hint        string   `json:"hint,omitempty"`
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

func validName(s string) bool {
	return s != "" && !strings.ContainsAny(s, `/\`) && s != "." && s != ".."
}

func leafName(op Operation, original string) string {
	if op.NewName != "" {
		return op.NewName
	}
	return original
}

func (op Operation) excluded() bool {
	return op.Decision == Rejected
}

// PreviewPlan is read-only: it validates inputs and produces visual-review data.
// It does not mutate the snapshot, disk, cloud or plan.
func PreviewPlan(s Snapshot, p Plan) ([]Preview, []Finding) {
	previews, _, findings := evaluate(s, p)
	return previews, findings
}

// ProposedTree is a pure Snapshot+Plan projection. It never touches the filesystem.
func ProposedTree(s Snapshot, p Plan) ([]Node, []Finding) {
	_, nodes, findings := evaluate(s, p)
	return nodes, findings
}

// ExcludeOperation maps UI Exclude onto the existing rejected decision.
func ExcludeOperation(op Operation) Operation {
	op.Decision = Rejected
	return op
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
