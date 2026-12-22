export type Action = 'move' | 'rename' | 'archive' | 'merge' | 'create' | 'copy' | 'delete';
export type Decision = 'pending' | 'approved' | 'changes_requested' | 'rejected';
export type Severity = 'info' | 'warning' | 'blocker';
export type Change = {
  id: string;
  title: string;
  action: Action;
  source: string;
  destination: string;
  root: string;
  // Whole-subtree moves automatically include all descendants.
  nodeCount: number;
  fileCount: number;
  folderCount: number;
  childNames: string[];
  reason: string;
  risk: Severity;
  warning?: string;
  hasConflict?: boolean;
  dependencies?: string[];
};
export type ChangeGroup = { id: string; label: string; subtitle: string; changeIds: string[] };
