import type { Change, ChangeGroup } from './types';

// Fictitious example data. No real employee names or confidential content.
// Direct-child names, subtree counts and paths are deliberately illustrative.
export const demoChanges: Change[] = [
  {
    id: 'chg-001', title: '#Candidates → Candidates', action: 'move',
    source: 'G:\\Shared Drives\\Management\\HR\\#Candidates',
    destination: 'G:\\Shared Drives\\Management\\HR\\People\\Candidates', root: 'Management / HR',
    nodeCount: 125, fileCount: 83, folderCount: 42,
    childNames: ['2026 Interviews/', 'Occupational Therapy/', 'Speech Pathology/', 'Candidate A/', 'Candidate B/', '… 37 further folders and files'],
    reason: 'Consolidate candidate working records under People without changing document contents.',
    risk: 'warning', warning: 'Sensitive candidate records: verify access at the destination and review duplicate applicants before execution.'
  },
  {
    id: 'chg-002', title: '#TERMINATED → Former Employees', action: 'move',
    source: 'G:\\Shared Drives\\Management\\HR\\#EMPLOYEE FILES\\#TERMINATED',
    destination: 'G:\\Shared Drives\\Management\\HR\\People\\Former Employees', root: 'Management / HR',
    nodeCount: 316, fileCount: 267, folderCount: 49,
    childNames: ['Former Employee A/', 'Former Employee B/', 'Former Employee C/', 'Never Commenced — review/', '… 45 further entries'],
    reason: 'Use neutral naming and consolidate historical employment records.', risk: 'blocker', hasConflict: true,
    warning: 'This subtree mixes former employees, contractors and people who never commenced. Classification must be resolved before approval.'
  },
  {
    id: 'chg-003', title: 'Letter Templates → Published Letters', action: 'move',
    source: 'G:\\Shared Drives\\Management\\HR\\Letter Templates',
    destination: 'G:\\Shared Drives\\Management\\HR\\Templates (Published)\\Letters', root: 'Management / HR',
    nodeCount: 16, fileCount: 15, folderCount: 1,
    childNames: ['Offer Letter.docx', 'Reference Letter.docx', 'Formal Warning.docx', 'Legacy/', '… additional files'],
    reason: 'Consolidate manager-facing letter templates.', risk: 'warning',
    warning: 'Separate editable master templates from approved copies; do not relocate the folder as one unit until classified.'
  },
  {
    id: 'chg-004', title: 'Policy Register → Registers', action: 'move',
    source: 'G:\\Shared Drives\\Document Library\\HR\\Policies\\Policy Register',
    destination: 'G:\\Shared Drives\\Document Library\\Registers\\Policy Register', root: 'Document Library',
    nodeCount: 1, fileCount: 1, folderCount: 0, childNames: [],
    reason: 'Place the controlled document register at the Document Library root.', risk: 'info'
  },
  {
    id: 'chg-005', title: 'Historical Contract Templates → Archive', action: 'archive',
    source: 'G:\\Shared Drives\\Management\\HR\\Employment Agreement Templates\\Legacy',
    destination: 'G:\\Shared Drives\\Document Library\\HR\\Employment Templates\\Archive\\Legacy', root: 'Document Library',
    nodeCount: 45, fileCount: 42, folderCount: 3,
    childNames: ['2023/', '2024/', 'Word Macros/', 'Historical Employment Agreement.dotm', '… additional files'],
    reason: 'Keep old contracts retrievable while separating historical material from the master.', risk: 'warning',
    warning: 'Validate Word macro templates and any executed contracts before archiving. Cross-Shared-Drive permissions may change.'
  }
];

export const demoGroups: ChangeGroup[] = [
  { id: 'management', label: 'Management / HR', subtitle: 'Personnel and manager templates', changeIds: ['chg-001','chg-002','chg-003'] },
  { id: 'library', label: 'Document Library', subtitle: 'Controlled masters and archives', changeIds: ['chg-004','chg-005'] }
];
