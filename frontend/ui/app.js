const paths={Merge:'M6 4v4c0 5 6 5 6 9v4m6-17v4c0 5-6 5-6 9m-4 0 4 4 4-4',Move:'M3 6h15l-4-4m4 4-4 4M21 18H6l4 4m-4-4 4-4',Rename:'M4 16 17 3l4 4L8 20l-5 1zM14 6l4 4',Archive:'M3 4h18v5H3zM5 9v12h14V9M10 13h4',New:'M12 5v14M5 12h14',folder:'M2 5h8l2 3h10v12H2z',file:'M5 2h9l5 5v15H5zM14 2v6h5',caret:'M9 6l6 6-6 6',ok:'M4 12l5 5L20 6',alert:'M12 3 2 21h20zM12 10v4m0 3v.2',tree:'M4 3v15h6M4 7h6M10 4h10v6H10zM10 15h10v6H10z',list:'M3 6h2m4 0h12M3 12h2m4 0h12M3 18h2m4 0h12',history:'M3 11a9 9 0 1 1 2 7M3 4v7h7m2-4v6l4 2',edit:'M12 5v14M5 12h14',reset:'M3 11a9 9 0 1 1 2 7M3 4v7h7'}
const icon=k=>'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="'+paths[k]+'"/></svg>'
const logo='<svg style="width:34px;height:34px" viewBox="0 0 32 32"><path fill="#54e2bc" d="M1 6Q1 3 4 3H13L17 8H28Q31 8 31 11V25Q31 28 28 28H4Q1 28 1 25Z"/><path stroke="#122139" stroke-width="4" d="M16 11v13M9.5 17.5h13"/></svg>'
const seed=[
['Move','Management/HR/Letter Templates','Management/HR/People/Letters','Keep standard letters together with the other people resources.','Letter of Offer.docx|Confirmation of Employment.docx|Welcome Letter.docx|Offboarding/Farewell Letter.docx|Offboarding/Exit Interview.docx'],
['Rename','Management/HR/Employee Files','Management/HR/Employee Records','Use consistent wording for personnel records.','Current/Example A.pdf|Former/Example B.pdf'],
['Archive','Management/HR/Old Contracts','Management/Archive/Old Contracts','Separate superseded templates from current agreements.','Template 2021.dotx|Template 2022.dotx'],
['Move','Management/HR/Interview Guides','Management/HR/Recruitment/Interview Guides','Group hiring resources by task.','Admin.docx|Clinical.docx'],
['Rename','Document Library/PDs','Document Library/Position Descriptions','Make the folder name clear to new staff.','Therapist.gdoc|Reception.gdoc'],
['Move','Document Library/Checklists','Document Library/Forms/Checklists','A folder already exists at this destination. Merge the folders, edit the path or exclude this move.','Onboarding.docx|Screening.docx|Induction/First week.pdf',true],
['Archive','HR Drive/Legacy Guides','HR Drive/Archive/Legacy Guides','Keep previous guides available for reference.','Induction 2020.pdf|Policy Guide 2021.pdf'],
['Rename','HR Drive/Staff Handbook.pdf','HR Drive/Employee Handbook.pdf','Match the title printed on the cover.',''],
['Move','HR Drive/Training Videos','HR Drive/Training/Training Videos','Group learning material together.','Welcome.mp4|Phone System.mp4'],
['Archive','Document Library/Old Forms','Document Library/Archive/Old Forms','Retain withdrawn forms separately.','Form A.docx|Form B.docx'],
['Move','Management/HR/Pay Guides','Management/HR/Remuneration/Pay Guides','Keep pay guides with remuneration tools.','Pay Scale.pdf'],
['Rename','HR Drive/WHS','HR Drive/Health and Safety','Expand the abbreviation for readability.','Emergency Plan.pdf|Inspection.pdf']]
const $=id=>document.getElementById(id),esc=s=>s.replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;').replaceAll("'","&#39;"),base=s=>s.split('/').pop()
const workspace={native:false,root:'',roots:[],displayPrefix:'',name:'',nodeCount:0,errorCount:0,lastDirectory:'',snapshotId:'',created:'',scan:{running:false,visited:0,errors:0},error:''}
function win(s){return workspace.native?winNative(s):'G:\\Shared Drives\\'+s.replaceAll('/','\\')}
function winNative(s){
 const roots=workspace.roots||[]
 if(roots.length>1){
  if(!s)return roots.map(r=>r.path).join(' · ')
  const first=s.split('/')[0]
  const hit=roots.find(r=>r.name===first)||roots.find(r=>r.name.toLowerCase()===first.toLowerCase())
  if(!hit)return s.replaceAll('/','\\')
  const rest=s.includes('/')?s.slice(s.indexOf('/')+1).replaceAll('/','\\'):''
  return hit.path.replace(/[\\/]+$/,'')+(rest?'\\'+rest:'')
 }
 if(!s)return workspace.root
 const slash=s.replaceAll('/','\\')
 if(workspace.displayPrefix)return workspace.displayPrefix.replace(/[\\/]+$/,'')+'\\'+slash
 const rest=slash.includes('\\')?slash.slice(slash.indexOf('\\')+1):''
 return workspace.root.replace(/[\\/]+$/,'')+(rest?'\\'+rest:'')
}
let data=seed.map(([type,from,to,why,files,block],i)=>({type,from,to,why,files:files?files.split('|'):[],block,i,status:'Pending',note:''}))
let page=4,idx=0,filter='All',q='',after=false,logs=[],activity=null,done=false
const menu=['Review','Folder tree','Activity'],btn=(label,fn,style='')=>'<button class="'+style+'" onclick="'+fn+'">'+label+'</button>',count=s=>data.filter(d=>d.status===s).length,visible=()=>data.filter(d=>(filter==='All'||filter===d.type||filter===d.status||filter==='Conflict'&&d.block&&d.status!=='Excluded')&&[d.from,d.to,...d.files].join(' ').toLowerCase().includes(q.toLowerCase()))
// The demo snapshot includes an existing destination with a shared subfolder.
const existing=['Onboarding.docx','Safety.docx','Induction/First day.pdf']
function relFiles(parent){
 if(!parent||typeof nodes==='undefined')return []
 const prefix=parent.toLowerCase()+'/'
 const cut=parent.length+1
 return nodes.filter(n=>n.kind==='file'&&(n.path||'').toLowerCase().startsWith(prefix)).map(n=>n.path.slice(cut))
}
function filesOf(d){
 if(!d)return []
 if(workspace.native){
  const live=relFiles(d.from)
  return live.length?live:d.files||[]
 }
 return d.files||[]
}
function destFolder(d){
 if(!d)return false
 if(!workspace.native)return d.from===seed[5][1]&&d.to.toLowerCase()===seed[5][2].toLowerCase()
 const to=(d.to||'').toLowerCase()
 return !!to&&to!==(d.from||'').toLowerCase()&&nodes.some(n=>n.kind==='folder'&&(n.path||'').toLowerCase()===to)
}
const atTarget=d=>destFolder(d)
function mergeInventory(d){
 if(!workspace.native||!d)return existing
 return relFiles(d.to)
}
function mergePlan(d){
 const had=mergeInventory(d),incoming=filesOf(d)
 const result=[...had],left=[],pending=[],renamed=[],skipped=[]
 const key=s=>s.toLowerCase()
 const reserved=new Set([...had,...incoming].map(key))
 incoming.forEach((file,i)=>{
   if(!had.some(f=>key(f)===key(file))){result.push(file);return}
   const split=file.lastIndexOf('.')>file.lastIndexOf('/')?file.lastIndexOf('.'):file.length
   let n=2,name
   do{name=file.slice(0,split)+' ('+(n++)+')'+file.slice(split)}while(reserved.has(key(name)))
   reserved.add(key(name))
   const choice=d.choices?.[i]??d.choices?.[file]
   if(choice==='both'){result.push(name);renamed.push(name)}
   else if(choice==='leave')left.push(file)
   else if(choice==='skip')skipped.push(file)
   else pending.push(file)
 })
 return {result,left,pending,renamed,skipped}
}
function mergeEdit(mode,i,choice){
 const d=data[idx]
 if(done||!atTarget(d))return
 if(workspace.native)d.files=filesOf(d)
 if(mode==='choose'){d.choices=d.choices||{};d.choices[i]=choice;if(d.files[i])d.choices[d.files[i]]=choice}
 else {d.choices={};d.type=mode;d.action=mode==='Merge'?'merge':(d.original==='Archive'?'archive':'move')}
 d.status='Pending';d.decision='pending';d.note=''
 d.block=d.type!=='Merge'||mergePlan(d).pending.length>0
 logs.unshift(esc(base(d.from))+' · '+(mode==='choose'?esc(d.files[i])+' · '+(choice==='both'?'Keep both':choice==='skip'?'Skip':'Leave in source'):mode==='Merge'?'Merge proposed':'Merge cancelled'))
 if(typeof persistReview==='function')persistReview()
 if(!visible().includes(d)){filter='All';q=''}
 const y=$('detail').getBoundingClientRect().top
 draw()
 window.scrollBy(0,$('detail').getBoundingClientRect().top-y)
}
function mergePanel(d){
 const p=mergePlan(d),had=mergeInventory(d),files=filesOf(d),active=d.type==='Merge',title=esc(base(d.to))
 if(!active)return '<div class="combine"><b>'+title+' already exists</b><p class="muted">Compare the contents to confirm these folders serve the same purpose. Matching subfolders will combine.</p><div class="compare"><div>Incoming · '+files.length+branch(files)+'</div><div>Existing · '+had.length+branch(had)+'</div></div>'+(done?'':btn('Merge folders',"mergeEdit('Merge')",'green'))+'</div>'
 const picked=(f,i,v)=>d.choices?.[i]===v||d.choices?.[f]===v
 const kinds=workspace.native?['both','leave','skip']:['both','leave']
 const labels=workspace.native?['Keep both','Leave incoming in source','Skip']:['Keep both','Leave incoming in source']
 const choices=files.map((f,i)=>had.some(e=>e.toLowerCase()===f.toLowerCase())?
 '<div class="warn"><b>'+esc(f)+'</b> exists in both folders.'+mergeComparison(d,f,i)+(done?'':'<div class="flex wrap">'+kinds.map((v,j)=>btn((picked(f,i,v)?'✓ ':'')+labels[j],"mergeEdit('choose',"+i+",'"+v+"')",picked(f,i,v)?'green':'')).join('')+'</div>')+'</div>':'').join('')
 return '<div class="combine"><h3>Merge preview</h3><small>'+had.length+' existing files · '+files.length+' incoming files · No overwrites</small>'+(workspace.native?'<p class="muted">Compare bytes reads the two files locally. Synced files may download. Recycle Bin previews are separate from merge decisions.</p>':'')+choices+
 '<p class="muted">'+(p.pending.length?'Choose how to handle each matching file before approval.':p.left.length?'Source folder retained with '+p.left.map(esc).join(', '):'The empty source folder disappears after the merge.')+'</p>'+
 (p.renamed.length?'<p class="good">Incoming copy saved as '+p.renamed.map(esc).join(', ')+'</p>':'')+
 '<div class="tree"><div class="row root">'+icon('folder')+title+' · '+p.result.length+' files'+(p.pending.length?' so far':'')+'</div>'+branch(p.result)+'</div>'+(done?'':btn('Cancel merge',"mergeEdit('Move')",'plain'))+'</div>'
}

function conflicts(){let n=data.filter(x=>x.block&&x.status!=='Excluded').length;return n+' conflict'+(n===1?'':'s')}
function editor(d){
 return '<div class="path new"><b>+  Proposed path · Click to edit</b><textarea rows="2" spellcheck="false" aria-label="Proposed path" id="dest" onkeydown="keyPath(event)" oninput="validate(this)" onblur="savePath(this)">'+esc(win(d.to))+'</textarea><div id="hint" role="status">Enter to save · Esc to cancel</div></div>'
}
function check(d,value){
 if(workspace.native&&typeof checkNative==='function')return checkNative(d,value)
 const parts=value.trim().replaceAll('\\','/').split('/')
 if(parts.shift()?.toLowerCase()!=='g:'||parts.shift()?.toLowerCase()!=='shared drives'||parts.length<2)return 'Use a full path under G:\\Shared Drives.'
 const drive=seed.map(x=>x[1].split('/')[0]).find(x=>x.toLowerCase()===parts[0].toLowerCase())
 if(!drive)return 'Choose Management, HR Drive or Document Library.'
 parts[0]=drive
 if(parts.some(p=>!p||p.trim()!==p||/[. ]$|[<>:"|?*\x00-\x1f]/.test(p)||/^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)/i.test(p)))return 'Check the names and separators in this path.'
 const to=parts.join('/'),lower=to.toLowerCase(),src=d.from.toLowerCase()
 if(lower===src)return 'Choose a different name or location.'
 if(lower.startsWith(src+'/'))return 'A folder cannot move inside itself.'
 const overlap=x=>{x=x.toLowerCase();return x===lower||x.startsWith(lower+'/')||lower.startsWith(x+'/')}
 if(imported&&nodes.some(n=>(n.path.toLowerCase()===lower||n.kind==='file'&&lower.startsWith(n.path.toLowerCase()+'/')))&&!(d.from===seed[5][1]&&lower===seed[5][2].toLowerCase()))return 'Destination already exists.'
 if((overlap(seed[5][2])&&!(d.from===seed[5][1]&&lower===seed[5][2].toLowerCase()))||data.some(x=>x!==d&&(overlap(x.to)||overlap(x.from))))return 'This location conflicts with an existing folder or another change.'
 return {to}
}
function validate(el){
 const d=data[idx],result=check(d,el.value),dirty=el.value!==win(d.to)
 const error=dirty&&typeof result==='string'
 el.setAttribute('aria-invalid',String(error))
 $('hint').textContent=error?result:dirty?'Enter or click away to save · Esc to cancel · Resets to pending':'Enter to save · Esc to cancel'
 return result
}
function keyPath(e){
 if(e.isComposing)return
 if(e.key==='Escape'){e.preventDefault();e.target.value=win(data[idx].to);validate(e.target);e.target.blur()}
 if(e.key==='Enter'){e.preventDefault();if(typeof validate(e.target)!=='string')e.target.blur()}
}
function savePath(el){
 const d=data[idx];if(!d||done||el.value===win(d.to))return
 const result=validate(el)
 if(typeof result==='string'){el.focus();return}
 if(result.to===d.to){el.value=win(d.to);return}
 logs.unshift('Edited · '+esc(win(d.to))+' → '+esc(win(result.to)))
 d.choices={};d.to=result.to;d.status='Pending';d.decision='pending';d.note='';d.revision=(d.revision||1)+1
 if(workspace.native){
  const dest=nodes.find(n=>n.kind==='folder'&&(n.path||'').toLowerCase()===d.to.toLowerCase())
  d.block=!!dest&&dest.path.toLowerCase()!==d.from.toLowerCase()
  d.type=d.original==='Archive'?'Archive':d.original==='New'?'New':d.from.slice(0,d.from.lastIndexOf('/'))===d.to.slice(0,d.to.lastIndexOf('/'))?'Rename':'Move'
  const parentPath=d.to.slice(0,d.to.lastIndexOf('/')).toLowerCase()
  const parent=nodes.find(n=>n.kind==='folder'&&n.path.toLowerCase()===parentPath)
  const created=data.find(x=>x!==d&&x.type==='New'&&x.to.toLowerCase()===parentPath)
  d.destinationParentId=parent?.id||created?.targetIds?.[0]||''
  d.newName=base(d.to)
  d.action=({New:'create',Archive:'archive',Rename:'rename'})[d.type]||'move'
 }else{
  d.block=d.from===seed[5][1]&&d.to.toLowerCase()===seed[5][2].toLowerCase()
  d.type=(d.original||seed[d.i]?.[0])==='Archive'?'Archive':d.from.slice(0,d.from.lastIndexOf('/'))===d.to.slice(0,d.to.lastIndexOf('/'))?'Rename':'Move'
 }
 if(typeof persistReview==='function')persistReview()
 if(!visible().includes(d)){filter='All';q=''}
 if(page===0&&idx===d.i)draw()
}
document.addEventListener('pointerdown',e=>{
 const el=$('dest')
 if(!el||document.activeElement!==el||e.target===el||el.value===win(data[idx].to))return
 if(typeof validate(el)==='string'){e.preventDefault();return}
 const button=e.target.closest('button')
 if(button){
   e.preventDefault()
   const action=button.getAttribute('onclick')
   el.blur()
   const next=Array.from(document.querySelectorAll('button')).find(b=>b.getAttribute('onclick')===action)
   if(next)next.click()
 }
},true)
document.addEventListener('click',e=>{
 const el=$('dest')
 if(el&&document.activeElement===el&&e.target!==el&&el.value!==win(data[idx].to)&&typeof validate(el)==='string'){e.preventDefault();e.stopPropagation()}
},true)

function draw(){
$('nav').innerHTML='<b class="brand">'+logo+'DirectoryDoctor</b>'+btn(icon('folder')+'Plan','page=4;draw()',page===4?'active':'')+menu.map((x,i)=>btn(icon(['list','tree','history'][i])+x,i===2?'openActivity()':'page='+i+';draw()',page===i?'active':'')).join('')+'<small class="push">'+(workspace.native?(workspace.scan&&workspace.scan.running?'Scanning… '+workspace.scan.visited:esc(workspace.name||'No folder selected')):'Demo workspace')+'</small>'+btn(icon('reset')+' Reset','resetDemo()')
$('nav').innerHTML+=btn('<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="4"/><circle cx="12" cy="12" r="8"/><path stroke-width="4" d="M12 1v3m0 16v3M1 12h3m16 0h3M4 4l2 2m12 12 2 2M4 20l2-2M18 6l2-2"/></svg> Settings','page=3;draw()',page===3?'active':'')
if(page===4){wizard();return}
if(page===0&&workspace.native&&!data.length){
 $('app').innerHTML='<div class="flow"><h1>Review</h1><section class="panel pad"><h2>No changes to review yet</h2><p>Open a validated proposal from Plan to start reviewing changes.</p>'+btn('Go to Plan','page=4;draw()','green')+'</section></div>'
 return
}
if(page===3){settings();return}
let n=data.length-count('Pending'),pct=data.length?n/data.length*100:0
const heading=imported?'Imported plan':workspace.native?(esc(workspace.name)||'Select a folder'):'Shared drives clean-up'
const scanned=workspace.native&&(workspace.roots||[]).length>1?workspace.roots.length+' folders':workspace.root
const sub=page===0?(workspace.native?(scanned?esc(scanned)+' &nbsp; / &nbsp; ':'No folder scanned &nbsp; / &nbsp; ')+data.length+' changes &nbsp; / &nbsp; <span class="bad">'+conflicts()+'</span>': '3 shared drives &nbsp; / &nbsp; '+data.length+' changes &nbsp; / &nbsp; <span class="bad">'+conflicts()+'</span>'):page===1?(diffMode?'Compare current paths with pending and approved changes.':'Affected paths only · Pending changes are included in the preview.'):workspace.native?'History for this plan':'Decisions in this demo session'
$('app').innerHTML='<div class="flex top"><div><h1>'+[heading,'Folder tree','Activity'][page]+'</h1><small>'+sub+'</small></div><div class="push"><small>'+n+' of '+data.length+' reviewed</small><div class="progress"><div style="width:'+pct+'%"></div></div></div>'+btn(done?(workspace.native?'Dry run complete':'Simulation complete'):'Review plan','summaryPlan()','green')+'</div>'+(page===0?'<div class="grid"><section class="panel"><div class="filters line"><input type="search" aria-label="Search changes" placeholder="Search folders and files…" oninput="search(this.value)" id="search"><div class="tabs" id="tabs"></div></div><div class="list" id="list"></div></section><section class="panel right" id="detail"></section></div>':page===1?treeView():activityView())+'<p class="muted">'+(workspace.native?'Read-only · No files will be changed.':'Simulation only · No files will be changed. Refreshing clears decisions.')+'</p>'
if(!page){$('search').value=q;paint()}
}
function activityView(){
 const native=workspace.native&&activity&&activity.events&&activity.events.length
 const rows=native?activity.events.map(formatActivityRow).join(''):(logs.map(x=>'<div class="row line">'+x+'</div>').join('')||'Review a change to see your decisions here.')
 const recovery=workspace.native?(activity&&activity.recovery?activity.recovery:'Live execution is locked. Recovery for real filesystem changes is not available.'):'Simulation only. No files will be changed.'
 return '<section class="panel wide pad">'+rows+'<p class="muted">'+esc(recovery)+'</p><div class="flex wrap">'+btn('Download JSON','downloadReport()')+btn('Download text','downloadReportText()')+'</div></section>'
}
function formatActivityRow(e){
 const when=e.at?esc(e.at)+' · ':''
 const paths=(e.from||e.to)?esc(e.from||'')+' → '+esc(e.to||''):esc(e.operationId||'')
 if(e.kind==='journal')return '<div class="row line">'+when+'Dry-run · '+actionChip(e.action)+' · '+paths+' · '+esc(e.status||'')+(e.message?' · '+esc(e.message):'')+' · Not recoverable</div>'
 if(e.kind==='decision')return '<div class="row line">'+when+esc(e.status||e.decision||'Decision')+' · '+paths+'</div>'
 if(e.kind==='conflict')return '<div class="row line">'+when+'Conflict · '+paths+(e.message?' · '+esc(e.message):'')+'</div>'
 if(e.kind==='note')return '<div class="row line">'+when+'Note · '+paths+' · '+esc(e.note||'')+'</div>'
 return '<div class="row line">'+when+esc(e.kind||'event')+(e.message?' · '+esc(e.message):'')+'</div>'
}
function openActivity(){
 page=2
 if(workspace.native&&typeof loadActivity==='function'){Promise.resolve(loadActivity()).then(()=>draw());return}
 draw()
}
function downloadReport(){downloadReportKind('json')}
function downloadReportText(){downloadReportKind('text')}
function downloadReportKind(kind){
 const go=()=>{
  const payload=reportPayload()
  const body=kind==='text'?reportText(payload):(typeof pretty==='function'?pretty(payload):JSON.stringify(payload,null,2))
  const link=document.createElement('a')
  link.href=URL.createObjectURL(new Blob([body],{type:kind==='text'?'text/plain':'application/json'}))
  link.download=kind==='text'?'execution-report.txt':'execution-report.json'
  link.click()
  setTimeout(()=>URL.revokeObjectURL(link.href),1000)
 }
 if(workspace.native&&typeof loadActivity==='function'){Promise.resolve(loadActivity()).then(go);return}
 go()
}
function reportPayload(){
 if(workspace.native&&activity&&activity.format)return activity
 return {format:'DirectoryDoctor execution report',schemaVersion:'0.1',dryRun:true,executionEnabled:false,recoverable:false,recovery:'No files were changed. Dry-run steps cannot be rolled back because nothing moved.',events:logs.map(message=>({kind:'log',message}))}
}
function reportText(p){
 const ev=(p.events||[]).map(e=>[e.at,e.kind,e.action,e.status||e.decision,e.from,e.to,e.note||e.message].filter(Boolean).join(' · '))
 return ['DirectoryDoctor execution report','dryRun: '+!!p.dryRun,'executionEnabled: '+!!p.executionEnabled,'recoverable: '+!!p.recoverable,p.recovery||'',...ev].join('\n')
}
function search(v){q=v;idx=visible()[0]?.i;paint()}
function paint(){
$('tabs').innerHTML=['All','Move','Rename','Archive',...(data.some(d=>d.type==='Merge')?['Merge']:[]),...(data.some(d=>d.type==='New')?['New']:[]),'Conflict','Pending'].map(x=>btn(x,'filter=\''+x+'\';search(q)',filter===x?'on':'')).join('')
$('list').innerHTML=visible().map(d=>btn('<span class="ico '+d.type+'">'+icon(d.type)+'</span><span><b>'+esc(base(d.from))+'</b><small>'+actionText(d)+' · '+esc(d.from.split('/')[0]||'')+'</small></span><span class="push '+(d.block?'bad':'good')+'">'+(d.status==='Pending'?d.block?icon('alert'):'':d.status==='Approved'?icon('ok'):esc(d.status))+'</span>','idx='+d.i+';paint()','item '+(idx===d.i?'sel':''))).join('')||'<p class="pad">'+(workspace.native&&!data.length?'Scan a folder in Settings, then import a change plan.':'No matching changes')+'</p>'
let d=data[idx];if(!d){$('detail').innerHTML='<div class="pad">'+btn('Show all changes','filter=\'All\';q=\'\';idx=0;draw()')+'</div>';return}
document.querySelector('.sel')?.scrollIntoView({block:'nearest'})
let a=d.from.split('/'),b=d.to.split('/'),j=0;while(j<a.length&&j<b.length&&a[j]===b[j])j++
let path=(s,l,c)=>'<div class="path '+c+'"><b>'+l+'</b>'+esc(win(s.slice(0,j).join('/')))+'\\<mark>'+esc(s.slice(j).join('\\'))+'</mark></div>'
$('detail').innerHTML='<div class="pad line"><div class="flex"><span class="tag '+d.type+'">'+icon(d.type)+' '+actionText(d)+'</span><h2>'+esc(base(d.from))+'</h2><small class="push">'+esc(d.status)+'</small></div><p class="'+(d.block?'warn':'muted')+'">'+(d.type==='Merge'?'Matching subfolders combine into one destination. Existing files stay intact.':!workspace.native&&d.from===seed[5][1]&&!d.block?'Destination updated. Review the revised path.':esc(d.why))+'</p></div><div class="pad">'+(d.type==='New'?'':path(a,'−  Current path','old'))+(done?path(b,'+  Proposed path','new'):editor(d))+(atTarget(d)?mergePanel(d):d.files.length?'<div class="tree"><details open><summary class="row root">'+icon('caret')+icon('folder')+esc(base(d.to))+'<small class="push">'+d.files.length+' files inside</small></summary>'+branch(d.files)+'</details></div><p class="muted">One decision covers this folder and all contents. File names stay the same.</p>' :d.type==='New'?'<p class="muted">Create an empty folder.</p>':'<p class="muted">Only this file changes.</p>')+(d.note?'<p>Requested change · '+esc(d.note)+'</p>':'')+'</div><div class="foot flex">'+(done?'Simulation complete':btn('Exclude','decide(\'Excluded\')','plain')+btn('Request changes','requestEdit()')+(d.block?'':btn(icon('ok')+'Approve & next','decide(\'Approved\')','green push')))+'</div>'
}
function branch(files){let groups=new Map;for(let f of files){let [k,...r]=f.split('/');if(!groups.has(k))groups.set(k,[]);if(r.length)groups.get(k).push(r.join('/'))}return '<div class="kids">'+Array.from(groups,([k,r])=>r.length?'<details><summary class="row root">'+icon('caret')+icon('folder')+esc(k)+'</summary>'+branch(r)+'</details>':'<div class="row">'+icon('file')+esc(k)+'</div>').join('')+'</div>'}
function openBox(title,body){$('modal').innerHTML='<h2>'+title+'</h2>'+body+btn('Close','modal.close()','plain');$('modal').showModal()}
function requestEdit(){openBox('Request changes','<p>'+esc(base(data[idx].from))+'</p><textarea id="note" rows="4" placeholder="What should change?" aria-label="Requested changes">'+esc(data[idx].note)+'</textarea>'+btn('Save request & next','if($(\'note\').value.trim())decide(\'Revision\',$(\'note\').value.trim())','green'))}
function decide(status,note=''){if(done)return;let d=data[idx];if(status==='Approved'&&d.block)return;d.status=status;d.decision=({Approved:'approved',Excluded:'rejected',Revision:'changes_requested'})[status]||'pending';d.note=note;if(typeof persistReview==='function')persistReview();logs.unshift(esc(base(d.from))+' · '+status+' '+esc(note));$('modal').close();let pool=visible().filter(x=>x.status==='Pending');if(!pool.length){filter='All';q='';pool=data.filter(x=>x.status==='Pending')}idx=(pool.find(x=>x.i>idx)||pool[0]||d).i;draw();if(!pool.length)summaryPlan()}
function jump(i){page=0;filter='All';q='';idx=i;$('modal').close();draw()}
function putTree(root,path,leaf){
 const parts=(path||'').split('/').filter(Boolean)
 if(!parts.length)return
 let o=root
 parts.slice(0,-1).forEach(k=>o=o[k]??=Object.create(null))
 o[parts.at(-1)]=leaf
}
function treeView(){if(diffMode)return diffView();if(workspace.native&&!data.length)return '<section class="panel wide pad">'+treeTabs()+'<p class="muted">Import a plan to compare current and proposed paths.</p></section>';let root=Object.create(null);data.forEach(d=>{let use=after&&!d.block&&!['Excluded','Revision'].includes(d.status)
 if(workspace.native){
 const id=d.targetIds?.[0]
 if(d.type==='New'&&!use)return
 const path=use?(proposed.find(n=>n.id===id)?.path||d.to):(nodes.find(n=>n.id===id)?.path||d.from)
 putTree(root,path,{d,use})
 if(d.type==='Merge'||atTarget(d)){
 const dest=d.to,inv=mergeInventory(d)
 if(!use||d.type!=='Merge'){
 if(nodes.some(n=>n.kind==='folder'&&(n.path||'').toLowerCase()===dest.toLowerCase()))putTree(root,dest,{d,use:false,info:'Existing folder · '+inv.length+' files'})
 }else{
 const p=mergePlan(d)
 putTree(root,dest,{d,use:true,info:'Merged · '+p.result.length+' files'})
 if(p.left.length)putTree(root,d.from,{d,use:false,info:'Retained · '+p.left.length+' file'})
 }
 }
 return
 }
 let parts=(use?d.to:d.from).split('/'),o=root;parts.slice(0,-1).forEach(k=>o=o[k]??=Object.create(null));o[parts.at(-1)]={d,use}
 if(atTarget(d)){
 const lib=root['Document Library']??=Object.create(null)
 if(!use||d.type!=='Merge'){
 const forms=lib.Forms??=Object.create(null)
 forms.Checklists={d,use:false,info:'Existing folder · '+existing.length+' files'}
 }else{
 const p=mergePlan(d)
 o.Checklists.info='Merged · '+p.result.length+' files'
 if(p.left.length)lib.Checklists={d,use:false,info:'Retained · '+p.left.length+' file'}
 }
 }})
function render(o){return Object.entries(o).map(([k,v])=>v.info?'<div class="row">'+btn(icon('folder')+esc(k),'jump('+v.d.i+')','plain treeAction '+v.d.type)+'<small>'+v.info+'</small></div>':v.d?'<div class="row">'+btn(icon(v.d.files.length?'folder':'file')+esc(k),'jump('+v.d.i+')','plain treeAction '+v.d.type)+'<span class="tag '+v.d.type+'">'+actionText(v.d)+'</span><small>'+(v.d.block?'Blocked · ':esc(v.d.status)+' · ')+(v.use?'From '+esc(v.d.from):'Proposed '+esc(v.d.to))+'</small></div>':'<details open><summary class="row root">'+icon('caret')+icon('folder')+esc(k)+'</summary><div class="kids">'+render(v)+'</div></details>').join('')}
return '<section class="panel wide pad">'+treeTabs()+'<p class="muted">Blocked, excluded and returned items stay in place. Select a name to review.</p>'+render(root)+'</section>'}
function summaryPlan(){openBox(done?(workspace.native?'Dry run complete':'Simulation complete'):'Review plan','<p>'+count('Approved')+' approved · '+count('Excluded')+' excluded · '+count('Revision')+' for revision · '+count('Pending')+' pending</p>'+data.map(d=>btn(actionText(d)+' · '+esc(base(d.from))+' · '+esc(d.status),'jump('+d.i+')','plain')).join('')+(done?'<p>No files were changed.</p>':count('Pending')||count('Revision')?'<p class="warn">Review pending and returned items. Resolve or exclude any blocked moves.</p>':count('Approved')?(workspace.native?btn('Dry run','startDryRun()','green')+'<p class="muted">Live writes are locked. Dry run does not move files.</p>':btn('Simulate approved changes','done=true;logs.unshift(\'Simulation complete\');modal.close();draw();summaryPlan()','green')):'<p>All changes excluded.</p>'))}
function resetDemo(){openBox(workspace.native?'Reset session?':'Reset demo?','<p>'+(workspace.native?'Reload and clear this session? The last scanned folder stays on disk.':'Clear decisions and notes for this session?')+'</p>'+btn(workspace.native?'Reset':'Reset demo','location.reload()','green'))}
