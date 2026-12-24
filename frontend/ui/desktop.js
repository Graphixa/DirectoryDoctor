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
  try{await refreshNative();if(llm.hasKey)method='ai'}catch(e){workspace.error=String(e.message||e)}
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
  try{applyLLM(await api('GET','/api/settings'))}catch(e){workspace.error=e.message}
}
function applyStatus(s){
  workspace.native=true
  workspace.root=s.root||''
  workspace.roots=s.roots||[]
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
  if(!r.ok)throw Object.assign(Error(j&&j.error&&j.error.message||text||r.statusText),{findings:j?.findings,repairPlan:j?.repairPlan})
  return j
}
let scanPick=null
function scanPaths(){
  if(scanPick)return scanPick
  if(workspace.roots&&workspace.roots.length)return workspace.roots.map(r=>r.path)
  if(workspace.root)return [workspace.root]
  return []
}
function sameScan(a,b){
  const norm=xs=>xs.map(p=>p.replaceAll('/','\\').replace(/\\+$/,'').toLowerCase()).sort().join('\n')
  return norm(a)===norm(b)
}
async function pickDirectory(){
  try{
    const r=await api('POST','/api/directory')
    const paths=r.paths||(r.path?[r.path]:[])
    if(r.cancelled||!paths.length)return
    const picked=scanPaths()
    scanPick=[...picked]
    for(const path of paths){
      if(!scanPick.some(p=>p.toLowerCase()===path.toLowerCase()))scanPick.push(path)
    }
    if(!snapshotId)await startScan(scanPick)
    else draw()
  }catch(e){workspace.error=e.message;draw()}
}
async function addDirectory(){return pickDirectory()}
function dropDirectory(i){
  scanPick=scanPaths().filter((_,n)=>n!==i)
  draw()
}
async function rescanLast(){
  const paths=scanPaths()
  if(!paths.length)return pickDirectory()
  await startScan(paths)
}
async function startScan(path){
  const paths=Array.isArray(path)?path:path?[path]:scanPaths()
  if(generating||workspace.scan?.running||!paths.length)return
  if((data.length||proposal||draft||repair)&&!window.confirm('A new scan replaces the current snapshot, draft and review. Continue?'))return
  workspace.error=''
  try{
    await api('POST','/api/scan',{paths})
    await pollScan()
  }catch(e){workspace.error=e.message;draw()}
}
async function pollScan(){
  for(;;){
    const s=await api('GET','/api/scan')
    applyStatus(s)
    if(s.scan?.running&&page===4)draw()
    if(!s.scan||!s.scan.running){
      if(s.snapshotId&&!s.scan?.error&&s.snapshotId!==snapshotId){
        hydrateGraph(await api('GET','/api/snapshot'))
        scanPick=(workspace.roots||[]).map(r=>r.path)
        for(const p of scanPick)rememberDirectory(p)
        data=[];idx=0;done=false;filter='All';q=''
        imported=false
        logs.unshift('Scanned '+esc(workspace.name||s.root)+' · '+s.nodeCount+' entries')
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
  if(snapshotId!==snap.id)resetPlanning()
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
function scanPanel(){
  if(!workspace.native)return ''
  const scan=workspace.scan||{}
  const picked=scanPaths()
  const scanned=(workspace.roots&&workspace.roots.length)?workspace.roots.map(r=>r.path):(workspace.root?[workspace.root]:[])
  const dirty=picked.length&&!sameScan(picked,scanned)
  const list=picked.map((p,i)=>'<div class="row root">'+icon('folder')+'<span>'+esc(p)+'</span>'+(scan.running?'':btn('Remove','dropDirectory('+i+')','plain push'))+'</div>').join('')
  return '<section class="panel pad"><h2>Select directories</h2>'+
    '<p class="muted">Ctrl+click to choose more than one folder. A plan can then move items between them.</p>'+
    (list||'<p class="muted">Select folders to scan. DirectoryDoctor only reads names and metadata. Nothing is moved or deleted.</p>')+
    (workspace.root&&!dirty?'<p class="muted">'+workspace.nodeCount+' entries'+(workspace.errorCount?' · '+workspace.errorCount+' skipped':'')+'</p>':'')+
    (scan.running?'<p class="muted">Scanning… '+scan.visited+' items</p>'+btn('Cancel scan','cancelScan()','plain'):btn(picked.length?'Add directory':'Select directory','pickDirectory()',picked.length?'plain':'green')+(dirty||(!workspace.root&&picked.length)?btn('Scan','startScan()','green'):'')+(!dirty&&(workspace.lastDirectory||workspace.root)?btn('Rescan','rescanLast()','plain'):''))+
    (workspace.error?'<p class="warn">'+esc(workspace.error)+'</p>':'')+
    '</section>'
}
function workspacePanel(){
  return '<section class="panel pad"><h2>File operations</h2><p class="muted">Dry run is the only run mode. Live filesystem writes stay locked and cannot be turned on from this screen.</p>'+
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
function applyLLM(st){
  if(!st)return
  llm.provider=st.llmProvider||'openai'
  llm.baseURL=st.llmBaseURL||''
  llm.model=st.llmModel||'gpt-4o-mini'
  llm.hasKey=!!st.hasKey
  if(Array.isArray(st.providers)&&st.providers.length)llm.providers=st.providers
}
function llmProviderList(){
  return (llm.providers&&llm.providers.length)?llm.providers:[
    {id:'openai',name:'OpenAI',baseURL:'https://api.openai.com/v1'},
    {id:'openrouter',name:'OpenRouter',baseURL:'https://openrouter.ai/api/v1'},
    {id:'groq',name:'Groq',baseURL:'https://api.groq.com/openai/v1'},
    {id:'compatible',name:'OpenAI-compatible'}
  ]
}
function llmDefaultBase(id){
  const p=llmProviderList().find(x=>x.id===id)
  return (p&&p.baseURL)||''
}
const llmKeyMask='••••••••••••••••'
function llmPanel(){
  const custom=llm.provider==='compatible'
  const def=llmDefaultBase(llm.provider)
  const changing=!!(llm.hasKey&&llm.changing)
  const locked=!!(llm.hasKey&&!changing)
  const opts=llmProviderList().map(p=>'<option value="'+esc(p.id)+'"'+(llm.provider===p.id?' selected':'')+'>'+esc(p.name)+'</option>').join('')
  const keyBtns=changing?btn('Save new key','saveLLM()','green')+btn('Cancel','cancelLLMKey()','plain'):btn(locked?'Change API key':'Save LLM settings',locked?'changeLLM()':'saveLLM()','green')+(locked?btn('Save LLM settings','saveLLM()'):'')
  return '<section class="panel pad"><h2>LLM</h2><p class="muted">Optional. Choose a provider, save an API key, then pick a model from the list. The key is stored in this Windows account\'s credential store, not in config.json. Generated plans are untrusted and stay pending.</p>'+
    '<label class="muted">Provider<select id="llmProvider" aria-label="LLM provider" onchange="syncLLMBase()">'+opts+'</select></label>'+
    '<div id="llmBaseWrap"'+(custom?'':' hidden')+'><label class="muted">Base URL<input id="llmBaseURL" value="'+esc(llm.baseURL)+'" placeholder="https://api.openai.com/v1" aria-label="LLM base URL" spellcheck="false"></label></div>'+
    '<p class="muted" id="llmBaseLock"'+(custom?' hidden':'')+'>'+esc(def)+'</p>'+
    '<label class="muted">API key<input id="llmKey" type="password" autocomplete="new-password" spellcheck="false" placeholder="'+(changing?'Paste new key':'API key')+'"'+(locked?' value="'+llmKeyMask+'" readonly disabled':'')+' aria-label="LLM API key"></label>'+
    '<label class="muted">Model<select id="llmModel" aria-label="LLM model"'+(llm.hasKey?'':' disabled')+'><option value="'+esc(llm.model)+'" selected>'+esc(llm.model)+'</option></select></label>'+
    '<label class="muted">Manual model ID (optional)<input id="manualModel" placeholder="Overrides the list when saved"></label>'+
    '<p class="muted" id="llmModelsHint">'+(llm.hasKey?'Loading models…':'Save a key first to see available models.')+'</p>'+
    '<div class="flex wrap">'+keyBtns+(llm.hasKey?btn('Remove key','clearLLM()','plain'):'')+'</div>'+
    '<p class="muted" id="llmStatus">'+(llm.hasKey?'Key stored locally. Remove it before switching providers.':'No key saved.')+'</p></section>'
}
function changeLLM(){
  llm.changing=true
  if(typeof settings==='function'&&page===3)settings()
  const el=$('llmKey');if(el)el.focus()
}
function cancelLLMKey(){
  llm.changing=false
  if(typeof settings==='function'&&page===3)settings()
}
function syncLLMBase(){
  const p=$('llmProvider')&&$('llmProvider').value
  const wrap=$('llmBaseWrap')
  const lock=$('llmBaseLock')
  if(wrap)wrap.hidden=p!=='compatible'
  if(lock){lock.hidden=p==='compatible';lock.textContent=llmDefaultBase(p)}
}
async function saveLLM(){
  const box=$('llmStatus')
  try{
    const provider=$('llmProvider').value
    const body={llmProvider:provider,llmModel:$('manualModel').value.trim()||$('llmModel').value}
    if(provider==='compatible')body.llmBaseURL=$('llmBaseURL')?$('llmBaseURL').value:''
    const el=$('llmKey')
    const raw=el&&!el.disabled?el.value:''
    const key=raw===llmKeyMask?'':raw.trim()
    if(!key&&!llm.hasKey)throw Error('Enter an API key before saving.')
    if(key)body.llmAPIKey=key
    applyLLM(await api('POST','/api/settings',body))
    llm.changing=false
    llm.models=[]
    if(typeof settings==='function'&&page===3)settings()
    else if(box)box.textContent=llm.hasKey?'Key stored locally. Remove it before switching providers.':'No key saved.'
  }catch(e){if(box)box.textContent=e.message}
}
async function clearLLM(){
  const box=$('llmStatus')
  try{
    applyLLM(await api('POST','/api/settings',{clearKey:true}))
    llm.changing=false
    llm.models=[]
    if(typeof settings==='function'&&page===3)settings()
    else if(box)box.textContent='No key saved.'
  }catch(e){if(box)box.textContent=e.message}
}
let modelsReq=0
async function fillLLMModels(){
  const sel=$('llmModel')
  const hint=$('llmModelsHint')
  if(!sel||!llm.hasKey)return
  const n=++modelsReq
  if(hint)hint.textContent='Loading models…'
  try{
    const j=await api('GET','/api/settings/models')
    if(n!==modelsReq||!$('llmModel'))return
    const ids=Array.isArray(j.models)?j.models:[]
    llm.models=ids
    const cur=llm.model||'gpt-4o-mini'
    const extra=ids.includes(cur)?'':'<option value="'+esc(cur)+'" selected>'+esc(cur)+'</option>'
    sel.innerHTML=extra+ids.map(id=>'<option value="'+esc(id)+'"'+(id===cur?' selected':'')+'>'+esc(id)+'</option>').join('')
    sel.disabled=false
    sel.size=1
    if(hint)hint.textContent=ids.length?ids.length+(ids.length===1?' model available.':' models available.'):'No models returned. The saved model is still selected.'
  }catch(e){
    if(n!==modelsReq)return
    if(hint)hint.textContent=e.message
    const box=$('llmStatus')
    if(box)box.textContent=e.message
  }
}
function renderRun(s){
  if(!s)return ''
  const checks=(s.checks||[]).map(c=>'<div class="row">'+(c.severity==='error'?'<span class="bad">':'<span class="muted">')+esc(c.code||'')+'</span> '+esc(c.message||'')+(c.operationId?' · '+esc(c.operationId):'')+'</div>').join('')
  const steps=(s.steps||[]).map(x=>'<div class="row">'+actionChip(x.action)+' · '+esc(x.status||'')+' · '+esc(x.original||'')+' → '+esc(x.resulting||'')+(x.risk?' · '+esc(x.risk)+' risk':'')+(x.message?' · '+esc(x.message):'')+'</div>').join('')
  return (s.ok?'<p class="muted">Ready · '+(s.runnable||0)+' approved operations</p>':'<p class="warn">Preflight found problems.</p>')+checks+steps
}
function checkNative(d,value){
  const raw=value.trim()
  if(!workspace.root)return 'Scan a folder first.'
  const rel=relativeFromScan(raw)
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
  if(d.action==='move_selection')return 'Edit a selection by revising the plan and importing it again.'
  if(data.some(x=>x!==d&&!(x.type==='New'&&lower.startsWith(x.to.toLowerCase()+'/'))&&(overlap(x.to)||overlap(x.from))))return 'This location conflicts with an existing folder or another change.'
  return {to}
}
function relativeFromScan(raw){
  const roots=workspace.roots||[]
  if(roots.length>1){
    const norm=p=>p.replaceAll('/','\\').replace(/\\+$/,'')
    const full=norm(raw)
    let best=null
    for(const r of roots){
      const base=norm(r.path)
      if(full.toLowerCase()!==base.toLowerCase()&&!full.toLowerCase().startsWith(base.toLowerCase()+'\\'))continue
      const rest=full.slice(base.length).replace(/^[\\]+/,'').replaceAll('\\','/')
      const rel=r.name+(rest?'/'+rest:'')
      if(!best||base.length>best.len)best={rel,len:base.length}
    }
    return best?best.rel:null
  }
  const prefix=workspace.displayPrefix||workspace.root
  return relativeFromDisplay(raw,prefix,workspace.root,workspace.name)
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
