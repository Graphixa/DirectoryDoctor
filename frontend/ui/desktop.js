function startApp(){
  if(window.chrome&&window.chrome.webview){bootNative();return}
  draw()
}
async function bootNative(){
  workspace.native=true
  data=[]
  imported=false
  logs=[]
  done=false
  try{await refreshNative()}catch(e){workspace.error=String(e.message||e)}
  draw()
}
async function refreshNative(){
  const s=await api('GET','/api/status')
  applyStatus(s)
  if(s.snapshotId){
    hydrateGraph(await api('GET','/api/snapshot'))
  }else{
    hydrateGraph({id:'',nodes:[]})
  }
}
function applyStatus(s){
  workspace.native=true
  workspace.root=s.root||''
  workspace.displayPrefix=s.displayPrefix||''
  workspace.name=s.name||''
  workspace.nodeCount=s.nodeCount||0
  workspace.errorCount=s.errorCount||0
  workspace.lastDirectory=s.lastDirectory||''
  workspace.snapshotId=s.snapshotId||''
  workspace.created=s.created||workspace.created||''
  workspace.planId=s.planId||workspace.planId||''
  workspace.scan=s.scan||{running:false,visited:0,errors:0}
  workspace.error=(s.scan&&s.scan.error)||''
}
async function api(method,path,body){
  const r=await fetch(path,{method,headers:{Accept:'application/json','Content-Type':'application/json'},body:body?JSON.stringify(body):undefined})
  const text=await r.text()
  let j=null
  try{j=text?JSON.parse(text):null}catch{throw Error(text||r.statusText)}
  if(!r.ok)throw Error(j&&j.error&&j.error.message||text||r.statusText)
  return j
}
async function pickDirectory(){
  try{
    const r=await api('POST','/api/directory')
    if(r.cancelled||!r.path)return
    await startScan(r.path)
  }catch(e){workspace.error=e.message;draw()}
}
async function rescanLast(){
  const path=workspace.lastDirectory||workspace.root
  if(!path)return pickDirectory()
  await startScan(path)
}
async function startScan(path){
  workspace.error=''
  try{
    await api('POST','/api/scan',{path})
    await pollScan()
  }catch(e){workspace.error=e.message;draw()}
}
async function pollScan(){
  for(;;){
    const s=await api('GET','/api/scan')
    applyStatus(s)
    draw()
    if(!s.scan||!s.scan.running){
      if(s.snapshotId){
        hydrateGraph(await api('GET','/api/snapshot'))
        data=[]
        imported=false
        logs.unshift('Scanned '+esc(s.root)+' · '+s.nodeCount+' entries')
      }
      draw()
      return
    }
    await new Promise(ok=>setTimeout(ok,250))
  }
}
async function cancelScan(){
  try{await api('POST','/api/scan/cancel')}catch(e){workspace.error=e.message}
}
function hydrateProposed(list){
  proposed.length=0
  if(Array.isArray(list))proposed.push(...list)
}
function hydrateGraph(snap){
  snapshotId=snap.id||''
  nodes.length=0
  byPath.clear()
  for(const n of snap.nodes||[]){
    nodes.push(n)
    if(n.path)byPath.set(n.path,n)
  }
  hydrateProposed(snap.proposed)
  if(snap.created)workspace.created=snap.created
  example.snapshotId=snapshotId
  example.operations=[]
  if(typeof rebuildCurrentFolders==='function')rebuildCurrentFolders()
  const items=snap.review&&snap.review.items
  if(items&&items.length){
    data=items.map((d,i)=>({...d,i:d.i??i,files:d.files||[],status:d.status||'Pending',note:d.note||'',revision:d.revision||1,choices:d.choices||{}}))
    imported=!!snap.review.imported
    if(snap.review.planId)workspace.planId=snap.review.planId
    if(!logs.length)logs=['Resumed '+data.length+' changes']
  }
}
async function persistReview(isImport){
  if(!workspace.native||!snapshotId)return
  try{
    // ponytail: last-write-wins on overlapping POSTs; queue if reviewers start colliding.
    const rev=await api('POST','/api/plan',{imported:!!isImport,planId:workspace.planId||undefined,items:data})
    if(rev&&rev.planId)workspace.planId=rev.planId
    if(rev&&rev.proposed)hydrateProposed(rev.proposed)
    const by=new Map((rev&&rev.items||[]).map(x=>[x.id,x]))
    let dirty=false
    for(const d of data){
      const s=by.get(d.id)
      if(!s)continue
      if(s.revision&&s.revision!==d.revision){d.revision=s.revision;dirty=true}
      if(!!s.block!==!!d.block){d.block=!!s.block;dirty=true}
    }
    if(dirty&&typeof draw==='function')draw()
  }catch(e){
    workspace.error=e.message
    logs.unshift('Could not save review · '+esc(e.message))
    const box=$('result')
    if(box)box.textContent=e.message
    if(typeof draw==='function')draw()
  }
}
async function loadActivity(){
  try{activity=await api('GET','/api/activity')}catch(e){activity={format:'DirectoryDoctor execution report',dryRun:false,executionEnabled:false,recoverable:false,recovery:'Live execution is locked. Recovery for real filesystem changes is not available.',events:[],error:e.message}}
}
function workspacePanel(){
  if(!workspace.native)return ''
  const scan=workspace.scan||{}
  return '<section class="panel pad"><h2>General / Scanning</h2>'+
    (workspace.root?'<div class="row root">'+icon('folder')+'<span>'+esc(workspace.root)+'</span></div><p class="muted">'+workspace.nodeCount+' entries'+(workspace.errorCount?' · '+workspace.errorCount+' skipped':'')+'</p>':'<p class="muted">Select a folder to scan. DirectoryDoctor only reads names and metadata. Nothing is moved or deleted.</p>')+
    (scan.running?'<p class="muted">Scanning… '+scan.visited+' items</p>'+btn('Cancel scan','cancelScan()','plain'):btn('Select directory','pickDirectory()','green')+(workspace.lastDirectory||workspace.root?btn('Rescan','rescanLast()','plain'):''))+
    (workspace.error?'<p class="warn">'+esc(workspace.error)+'</p>':'')+
    '</section><section class="panel pad"><h2>File operations</h2><p class="muted">Dry run is the only run mode. Live filesystem writes stay locked and cannot be turned on from this screen.</p>'+
    (workspace.planId&&workspace.snapshotId?btn('Dry run','startDryRun()','green'):'<p class="muted">Import and approve a plan, then run a dry run from Review plan.</p>')+
    '</section><section class="panel pad"><h2>Safety</h2><p class="muted">Execution is locked. Dry run is the only run mode.</p><p class="muted">No files were changed. Dry-run steps cannot be rolled back because nothing moved.</p>'+
    btn('Download JSON','downloadReport()')+btn('Download text','downloadReportText()')+
    '</section><section class="panel pad"><h2>About</h2><p class="muted">DirectoryDoctor is a local-first review app. Live filesystem writes are disabled in this build.</p></section>'
}
async function startDryRun(){
  if(!workspace.native)return
  try{
    if(typeof persistReview==='function')await persistReview()
    openBox('Dry run','<p class="muted">Preflight…</p>')
    const pf=await api('POST','/api/preflight')
    if(!pf.ok){
      openBox('Preflight',renderRun(pf)+'<p class="warn">Fix blocked operations before a dry run.</p>')
      return
    }
    await api('POST','/api/dry-run')
    for(;;){
      const s=await api('GET','/api/dry-run')
      if(!s.running){
        done=true
        logs.unshift('Dry run · no files were changed')
        await loadActivity()
        draw()
        openBox('Dry run complete',renderRun(s.summary||s)+'<p>No files were changed.</p>')
        return
      }
      openBox('Dry run','<p class="muted">Checking '+(esc(s.current||''))+'…</p>'+btn('Cancel','cancelDryRun()','plain'))
      await new Promise(ok=>setTimeout(ok,200))
    }
  }catch(e){workspace.error=e.message;openBox('Dry run','<p class="warn">'+esc(e.message)+'</p>')}
}
async function cancelDryRun(){try{await api('POST','/api/dry-run/cancel')}catch(e){workspace.error=e.message}}
function renderRun(s){
  if(!s)return ''
  const checks=(s.checks||[]).map(c=>'<div class="row">'+(c.severity==='error'?'<span class="bad">':'<span class="muted">')+esc(c.code||'')+'</span> '+esc(c.message||'')+(c.operationId?' · '+esc(c.operationId):'')+'</div>').join('')
  const steps=(s.steps||[]).map(x=>'<div class="row">'+esc(x.action||'')+' · '+esc(x.status||'')+' · '+esc(x.original||'')+' → '+esc(x.resulting||'')+(x.risk?' · '+esc(x.risk)+' risk':'')+(x.message?' · '+esc(x.message):'')+'</div>').join('')
  return (s.ok?'<p class="muted">Ready · '+(s.runnable||0)+' approved operations</p>':'<p class="warn">Preflight found problems.</p>')+checks+steps
}
function checkNative(d,value){
  const raw=value.trim()
  if(!workspace.root)return 'Scan a folder first.'
  const prefix=workspace.displayPrefix||workspace.root
  const rel=relativeFromDisplay(raw,prefix,workspace.root,workspace.name)
  if(rel==null)return 'Stay inside the scanned folder.'
  const parts=rel.split('/')
  if(!parts.length||parts.some(p=>!p||p.trim()!==p||/[. ]$|[<>:"|?*\x00-\x1f]/.test(p)||/^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)/i.test(p)))return 'Check the names and separators in this path.'
  const to=parts.join('/'),lower=to.toLowerCase(),src=d.from.toLowerCase()
  if(lower===src)return 'Choose a different name or location.'
  if(lower.startsWith(src+'/'))return 'A folder cannot move inside itself.'
  const overlap=x=>{x=x.toLowerCase();return x===lower||x.startsWith(lower+'/')||lower.startsWith(x+'/')}
  const hit=nodes.find(n=>(n.path||'').toLowerCase()===lower)
  if(hit&&hit.kind==='file')return 'Destination already exists.'
  if(!hit&&nodes.some(n=>n.kind==='file'&&lower.startsWith((n.path||'').toLowerCase()+'/')))return 'Destination already exists.'
  if(data.some(x=>x!==d&&(overlap(x.to)||overlap(x.from))))return 'This location conflicts with an existing folder or another change.'
  return {to}
}
function relativeFromDisplay(raw,prefix,root,name){
  const norm=p=>p.replaceAll('/','\\').replace(/\\+$/,'')
  const full=norm(raw),base=norm(prefix)
  if(full!==base&&!full.toLowerCase().startsWith(base.toLowerCase()+'\\')){
    const rootN=norm(root)
    if(full!==rootN&&!full.toLowerCase().startsWith(rootN.toLowerCase()+'\\'))return null
    const rest=full.slice(rootN.length).replace(/^[\\]+/,'').replaceAll('\\','/')
    return name+(rest?'/'+rest:'')
  }
  return full.slice(base.length).replace(/^[\\]+/,'').replaceAll('\\','/')
}
