import { useEffect, useMemo, useState } from 'react';
import {
  Archive, ArrowDownRight, ArrowRight, Check, CheckCheck, ChevronDown, ChevronRight,
  CircleAlert, ClipboardList, FileText, Folder, FolderOpen, GitPullRequest,
  ListFilter, LockKeyhole, RotateCcw, Search, ShieldAlert, X
} from 'lucide-react';
import { demoChanges, demoGroups } from './demo';
import type { Action, Change, Decision } from './types';

type Filter = 'all' | 'pending' | 'approved' | 'changes_requested' | 'rejected' | 'blockers';
const decisionsInitial: Record<string, Decision> = {};
const actionLabels: Record<Action, string> = { move: 'Move', rename: 'Rename', archive: 'Archive', merge: 'Merge', create: 'Create', copy: 'Copy', delete: 'Delete' };

function actionIcon(action: Action) {
  if (action === 'archive') return <Archive size={15} />;
  if (action === 'delete') return <X size={15} />;
  return <ArrowDownRight size={15} />;
}

function PathView({ path, destination = false }: { path: string; destination?: boolean }) {
  const parts = path.split('\\');
  return <div className={'path-view ' + (destination ? 'dest' : 'source')} title={path}>
    <span className="path-prefix">{parts.slice(0, -2).join('\\')}\</span>
    <strong>{parts.slice(-2).join('\\')}</strong>
  </div>;
}

export function App() {
  const [decisions, setDecisions] = useState<Record<string, Decision>>(decisionsInitial);
  const [selectedId, setSelectedId] = useState(demoChanges[0].id);
  const [filter, setFilter] = useState<Filter>('all');
  const [search, setSearch] = useState('');
  const [expandedGroups, setExpandedGroups] = useState<Record<string, boolean>>({ management: true, library: true });
  const [showDescendants, setShowDescendants] = useState(true);
  const [reviewNotes, setReviewNotes] = useState<Record<string, string>>({});
  const [showHelp, setShowHelp] = useState(false);

  const getDecision = (id: string): Decision => decisions[id] || 'pending';
  const visible = useMemo(() => demoChanges.filter(c => {
    const status = decisions[c.id] || 'pending';
    return (filter === 'all' || (filter === 'blockers' ? c.hasConflict : status === filter)) &&
      [c.title, c.source, c.destination, c.reason].join(' ').toLowerCase().includes(search.toLowerCase());
  }), [decisions, filter, search]);
  const selected = demoChanges.find(c => c.id === selectedId) || demoChanges[0];
  const approved = demoChanges.filter(c => getDecision(c.id) === 'approved').length;
  const pending = demoChanges.filter(c => getDecision(c.id) === 'pending').length;
  const blockers = demoChanges.filter(c => c.hasConflict).length;
  const next = () => {
    const index = visible.findIndex(c => c.id === selectedId);
    const candidate = visible[index + 1] || visible[0];
    if (candidate) setSelectedId(candidate.id);
  };
  const decide = (decision: Decision, advance = false) => {
    if (decision === 'approved' && selected.hasConflict) return;
    setDecisions(previous => ({ ...previous, [selected.id]: decision }));
    if (advance) next();
  };
  const approveGroup = (ids: string[]) => {
    // Blockers are never inherited into a group approval.
    setDecisions(previous => {
      const nextState = { ...previous };
      for (const id of ids) {
        const change = demoChanges.find(c => c.id === id);
        if (change && !change.hasConflict) nextState[id] = 'approved';
      }
      return nextState;
    });
  };

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement) return;
      if (event.altKey || event.ctrlKey || event.metaKey) return;
      if (event.key.toLowerCase() === 'a') { event.preventDefault(); decide('approved', true); }
      if (event.key.toLowerCase() === 'r') { event.preventDefault(); decide('changes_requested', true); }
      if (event.key.toLowerCase() === 'j' || event.key === 'ArrowDown') { event.preventDefault(); next(); }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  const exportPlan = () => {
    const output = {
      schemaVersion: '0.1-review-demo',
      warning: 'Illustrative frontend review only. No approved execution manifest.',
      decisions: demoChanges.map(c => ({ id: c.id, action: c.action, source: c.source,
        destination: c.destination, decision: getDecision(c.id), note: reviewNotes[c.id] || '' }))
    };
    const url = URL.createObjectURL(new Blob([JSON.stringify(output, null, 2)], { type: 'application/json' }));
    const anchor = document.createElement('a');
    anchor.href = url;
    anchor.download = 'directorydoctor-review-demo.json';
    anchor.click();
    URL.revokeObjectURL(url);
  };

  return <div className="app-shell">
    <header className="header">
      <div className="logo"><span className="logo-mark"><FolderOpen size={19} /></span><span><strong>DirectoryDoctor</strong><small>Migration review workspace</small></span></div>
      <div className="header-context"><span className="tag demo-tag">DEMO DATA</span><span className="snapshot"><LockKeyhole size={13} /> Read-only planning</span></div>
      <button className="btn accent" onClick={exportPlan}><ClipboardList size={15} /> Export review JSON</button>
    </header>
    <section className="summary">
      <div className="summary-title"><span>Migration plan</span><strong>HR & Document Library reorganisation</strong><small>Illustrative snapshot · No live storage connected</small></div>
      <div className="stat"><b>{demoChanges.length}</b><span>Changes</span></div>
      <div className="stat green"><b>{approved}</b><span>Approved</span></div>
      <div className="stat orange"><b>{pending}</b><span>Pending</span></div>
      <div className="stat red"><b>{blockers}</b><span>Blocked</span></div>
    </section>
    <div className="workspace">
      <aside className="sidebar">
        <div className="section-head"><span>CHANGE EXPLORER</span><ListFilter size={14} /></div>
        <div className="searchbox"><Search size={15} /><input aria-label="Find a change" value={search} onChange={e => setSearch(e.target.value)} placeholder="Find path or operation" /></div>
        <div className="filter-row"><select aria-label="Filter changes" value={filter} onChange={e => setFilter(e.target.value as Filter)}>
          <option value="all">All changes</option><option value="pending">Pending</option><option value="approved">Approved</option>
          <option value="changes_requested">Needs revision</option><option value="rejected">Rejected</option><option value="blockers">Conflicts</option>
        </select></div>
        <div className="tree-scroller">{demoGroups.map(group => {
          const matching = group.changeIds.map(id => visible.find(c => c.id === id)).filter((c): c is Change => !!c);
          if (!matching.length) return null;
          const open = expandedGroups[group.id];
          return <div className="tree-group" key={group.id}>
            <div className="tree-group-header"><button className="group-expand" onClick={() => setExpandedGroups(p => ({...p,[group.id]: !open}))} aria-label={open?'Collapse group':'Expand group'}>{open?<ChevronDown size={14}/>:<ChevronRight size={14}/>}</button>
              <span className="group-label"><Folder size={15}/>{group.label}</span><span className="count">{matching.length}</span>
              <button className="group-approve" title="Approve eligible changes in group (conflicts excluded)" onClick={() => approveGroup(group.changeIds)}><CheckCheck size={15}/></button>
            </div>
            {open && matching.map(c => <button key={c.id} className={'change-tree-row '+(c.id===selected.id?'selected ':'')+(c.hasConflict?'has-conflict':'')} onClick={() => setSelectedId(c.id)}>
              <span className={'type-dot '+c.action}></span><span className="tree-name">{c.title}<small>{c.nodeCount} affected nodes · {actionLabels[c.action]}</small></span>
              <span className={'state-dot '+getDecision(c.id)} title={getDecision(c.id)}>{getDecision(c.id)==='approved'?<Check size={12}/>:c.hasConflict?<CircleAlert size={12}/>:null}</span>
            </button>)}
          </div>;
        })}{visible.length===0&&<p className="empty">No changes match your filter.</p>}</div>
        <div className="sidebar-foot"><GitPullRequest size={15}/><span>Review operations, not individual descendant path changes.</span></div>
      </aside>
      <main className="main-area">
        <div className="review-head"><div><span className="overline">REVIEW {demoChanges.findIndex(c=>c.id===selected.id)+1} OF {demoChanges.length}</span><h1>{selected.title}</h1></div>
          <div className="review-badges"><span className={'action-label '+selected.action}>{actionIcon(selected.action)} {actionLabels[selected.action]}</span><span className={'decision-label '+getDecision(selected.id)}>{getDecision(selected.id).replace('_',' ')}</span></div>
        </div>
        <div className="comparison-header"><span>STRUCTURAL DIFF</span><span>Parent folder operation · descendants inherit path change</span></div>
        <div className="diff-grid">
          <div className="diff-pane before"><div className="diff-title"><span>−</span> CURRENT LOCATION</div><PathView path={selected.source}/><div className="tree-visual"><div className="tree-line"><Folder size={17}/><b>{selected.source.split('\\').at(-1)}</b><span className="tree-sub">{selected.nodeCount} nodes</span></div>
          {selected.childNames.slice(0,3).map(child=><div className="tree-line child" key={child}><span className="tree-rail">└</span>{child.endsWith('/')?<Folder size={14}/>:<FileText size={14}/>}<span>{child}</span></div>)}
          <div className="tree-line child subdued">└ … contents move with the folder</div></div></div>
          <div className="diff-pane after"><div className="diff-title"><span>+</span> PROPOSED LOCATION</div><PathView path={selected.destination} destination/><div className="tree-visual"><div className="tree-line"><Folder size={17}/><b>{selected.destination.split('\\').at(-1)}</b><span className="tree-sub">{selected.nodeCount} nodes</span></div>
          {selected.childNames.slice(0,3).map(child=><div className="tree-line child" key={child}><span className="tree-rail">└</span>{child.endsWith('/')?<Folder size={14}/>:<FileText size={14}/>}<span>{child}</span></div>)}
          <div className="tree-line child subdued">└ … contents retained</div></div></div>
        </div>
        <div className="impact-bar"><div><strong>{selected.nodeCount}</strong><span>Total affected nodes</span></div><div><strong>{selected.folderCount}</strong><span>Folders</span></div><div><strong>{selected.fileCount}</strong><span>Files</span></div><div><strong>0</strong><span>Content edits</span></div></div>
        <div className="detail-tabs"><button className="active">Details & descendants</button><button onClick={()=>setShowHelp(true)}>How review works</button></div>
        <div className="details-content"><div className="detail-row"><h3>Why this change?</h3><p>{selected.reason}</p></div>
          {selected.warning && <div className={'notice '+(selected.hasConflict?'blocker':'warning')}><ShieldAlert size={18}/><div><b>{selected.hasConflict?'Blocking conflict — approval unavailable':'Preflight review required'}</b><p>{selected.warning}</p></div></div>}
          <div className="descendant-heading"><button onClick={()=>setShowDescendants(p=>!p)}>{showDescendants?<ChevronDown size={15}/>:<ChevronRight size={15}/>} Affected contents</button><span>Entire subtree · {selected.nodeCount} nodes</span></div>
          {showDescendants && <div className="descendant-list">{selected.childNames.map((child,i)=><div key={i}><span>│</span>{child.endsWith('/')?<Folder size={15}/>:<FileText size={15}/>}<span>{child}</span><small>inherited</small></div>)}</div>}
          <div className="note-label">Review note / requested revision</div><textarea value={reviewNotes[selected.id]||''} onChange={e=>setReviewNotes(p=>({...p,[selected.id]:e.target.value}))} placeholder="Explain what should change, or record why this is approved…" rows={2} />
        </div>
      </main>
    </div>
    <footer className="review-toolbar"><div className="toolbar-note"><LockKeyhole size={15}/><span>No files will be moved, renamed or archived.</span></div>
      <div className="toolbar-actions"><button className="btn ghost" onClick={()=>setShowHelp(true)}>Shortcuts</button><button className="btn" onClick={()=>decide('rejected',true)}><X size={15}/> Reject & Next</button><button className="btn" onClick={()=>decide('changes_requested',true)}><RotateCcw size={15}/> Request Changes & Next <kbd>R</kbd></button><button className="btn accent" disabled={Boolean(selected.hasConflict)} onClick={()=>decide('approved',true)}><Check size={16}/> Approve & Next <kbd>A</kbd></button><button className="btn ghost" onClick={next}>Skip <ArrowRight size={14}/></button></div>
    </footer>
    {showHelp && <div className="modal-backdrop" onMouseDown={()=>setShowHelp(false)}><div className="modal" onMouseDown={e=>e.stopPropagation()} role="dialog" aria-modal="true" aria-labelledby="help-title"><button className="modal-close" onClick={()=>setShowHelp(false)}>×</button><h2 id="help-title">Review large trees safely</h2><p>Each row is an <strong>operation</strong>. A folder move counts all descendants as affected nodes, but still represents one logical operation. Expand its contents before approving.</p><p><strong>Group approval</strong> approves eligible operations only; blocked changes remain unapproved. Revisions must invalidate prior approval once backed by the Go plan model.</p><p><kbd>A</kbd> approve and next · <kbd>R</kbd> request changes and next · <kbd>J</kbd> or <kbd>↓</kbd> next</p><p className="muted">This prototype uses fictitious local data. It has no live scan, Wails bridge, or execution facility.</p></div></div>}
  </div>;
}
