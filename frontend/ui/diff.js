let diffMode=false
function treeTabs(){
 return '<div class="tabs">'+btn('Current','diffMode=false;after=false;draw()',!diffMode&&!after?'on':'')+
 btn('Proposed','diffMode=false;after=true;draw()',!diffMode&&after?'on':'')+
 btn('Diff','diffMode=true;draw()','diffTab'+(diffMode?' selected':''))+'</div>'
}
// One logical branch owns both cells. Pair by operation and relative path,
// so neither traversal order nor repeated basenames determine identity.
// Destination-only container IDs in the demo are planning placeholders.
const currentFolders=new Set()
function rebuildCurrentFolders(){
 currentFolders.clear()
 const paths=workspace.native?nodes.map(n=>n.path):[...seed.map(row=>row[1]),seed[5][2]]
 for(const path of paths){
  if(!path)continue
  const parts=path.toLowerCase().split('/')
  while(parts.length){currentFolders.add(parts.join('/'));parts.pop()}
 }
}
rebuildCurrentFolders()
function actionNames(d){
 if(d.type!=='Move')return [d.type]
 const parent=p=>p.slice(0,p.lastIndexOf('/')).toLowerCase()
 if(parent(d.from)===parent(d.to))return ['Rename']
 return base(d.from)===base(d.to)?['Move']:['Move','Rename']
}
function actionText(d){return actionNames(d).join(' + ')}
function alignedTree(){
 const root=new Map()
 const covered=new Set()
 const emptyFolders=[]
 if(workspace.native){
  const parents=new Set(nodes.map(n=>n.path?.slice(0,n.path.lastIndexOf('/'))))
  for(const n of nodes)if(n.kind==='folder'&&!parents.has(n.path))emptyFolders.push(n.path)
 }
 const creations=new Map(data.filter(d=>d.type==='New'&&isApplied(d)).map(d=>[d.to.toLowerCase(),d]))
 const placed=new Set()
 // Pair by operation id and relative descendant path. Ancestors share a row by
 // both-side segments so extra levels stay blank, never by basename alone.
 function add(map,a,b,folder,op=null,signs=['',''],ident){
   const key=ident??JSON.stringify([a,b,op?.i??null])
   if(!map.has(key))map.set(key,{names:[a,b],folder,op,signs,children:new Map()})
   return map.get(key)
 }
 function place(from,to,op,files,changed,merged=false,had=[]){
   const opKey=op?'op:'+op.i:''
   const newOnly=op?.type==='New'&&changed
   const paths=[(newOnly?to:from).split('/'),to.split('/')]
   const names=paths.map(p=>p.pop())
   let map=root
   for(let i=0;i<Math.max(...paths.map(p=>p.length));i++){
     const [a,b]=paths.map(p=>p[i]??null)
     const fresh=b&&!currentFolders.has(paths[1].slice(0,i+1).join('/').toLowerCase())
     const targetPath=paths[1].slice(0,i+1).join('/')
     const sourcePath=paths[0].slice(0,i+1).join('/')
     const create=fresh&&creations.get(targetPath.toLowerCase())
     const left=newOnly&&fresh?null:a
     const parent=add(map,left,b,true,null,['',fresh?'+':''])
     if(create&&!placed.has(create)){parent.op=create;placed.add(create)}
     parent.paths=[left?sourcePath:null,b?targetPath:null]
     parent.fresh=!!fresh
     map=parent.children
   }
   const signs=changed?['−','+']:['','']
   const folder=byPath.get(from)?.kind!=='file'
   if(newOnly&&placed.has(op))return
   const top=add(map,newOnly?null:names[0],names[1],folder,op,merged?['−','']:signs,newOnly?JSON.stringify([null,names[1],null]):opKey||undefined)
   if(newOnly){placed.add(op);top.op=op;top.fresh=true}
   top.paths=[newOnly?null:from,to]
   top.affected=files.length
   if(!newOnly)covered.add(from)
   // The review inventory contains only files. Retain empty directory leaves too.
   if(op&&folder&&!newOnly){
    for(const path of emptyFolders){
     if(!path.startsWith(from+'/'))continue
     const relative=path.slice(from.length+1)
     files.push([relative,relative,changed,true])
    }
   }
   for(const [src,dst,moved,empty] of files){
     let branch=top.children
     const parts=src.split('/'),target=dst.split('/')
     for(let j=0;j<parts.length;j++){
       const isFolder=empty||j<parts.length-1
       const rel=parts.slice(0,j+1).join('/')
       const common=merged&&isFolder&&had.some(f=>f.startsWith(rel+'/'))
       const item=add(branch,parts[j],target[j],isFolder,null,moved?['−',common?'':'+']:['',''],opKey?opKey+':'+rel:undefined)
       item.paths=[from+'/'+rel,to+'/'+target.slice(0,j+1).join('/')]
       covered.add(item.paths[0])
       if(!moved&&isFolder)item.signs=['','']
       branch=item.children
     }
   }
 }
 for(const d of data){
   const active=isApplied(d)
   const merge=active&&d.type==='Merge'
   const existingTarget=atTarget(d)
   const inv=merge||existingTarget?mergeInventory(d):[]
   if(existingTarget)place(d.to,d.to,null,inv.map(f=>[f,f,false]),false,false,inv)
   const plan=merge?mergePlan(d):null
   let k=0
   const files=[],retained=[]
   for(const f of filesOf(d)){
     if(plan?.left.includes(f)){retained.push([f,f,false]);continue}
     if(plan?.skipped?.includes(f)){retained.push([f,f,false]);continue}
     const renamed=merge&&inv.some(x=>x.toLowerCase()===f.toLowerCase())
     files.push([f,renamed?plan.renamed[k++]:f,active])
   }
   if(retained.length)place(d.from,d.from,null,retained,false,false,inv)
   place(d.from,active?d.to:d.from,d,files,active,merge,inv)
 }
 // Keep the complete scan available without duplicating changed subtrees.
 if(workspace.native&&!diffPrefs.focus){
  const busy=new Set()
  function mark(map){
   for(const n of map.values()){
    if(n.paths?.[0])busy.add(n.paths[0])
    if(n.children.size)mark(n.children)
   }
  }
  mark(root)
  for(const n of nodes){
   if(!n.path||busy.has(n.path)||covered.has(n.path))continue
   const parts=n.path.split('/')
   let map=root,path=''
   for(let i=0;i<parts.length;i++){
    path=path?path+'/'+parts[i]:parts[i]
    if(covered.has(path))break
    const item=add(map,parts[i],parts[i],i<parts.length-1||n.kind!=='file')
    item.paths=[path,path]
    map=item.children
   }
  }
 }
 return root
}

const isApplied=d=>!d.block&&!['Excluded','Revision'].includes(d.status)
const diffPrefs={focus:false,inherited:false,connections:true}
let diffRows=[],changeRows=[],selectedRow=null
function colourFor(name){
 return ['Move','Rename','New','Merge','Archive','Recycle','Conflict'].includes(name)?name:'Neutral'
}
function actionChip(action){
 const type=({move:'Move',move_selection:'Move',archive:'Archive',rename:'Rename',merge:'Merge',create:'New',recycle:'Recycle'})[action]
 return typeof type==='string'?'<span class="badge '+type+'">'+type+'</span>':esc(action||'step')
}
function describeTree(map,inherited=''){
 let total=0
 for(const n of map.values()){
  const d=n.op
  n.tags=d?(d.status==='Excluded'?['Excluded']:d.status==='Revision'?['Returned']:d.block?['Conflict']:actionNames(d)):n.fresh?['New']:[]
  n.tone=colourFor(n.tags[0]||inherited)
  n.direct=!!d||n.fresh
  n.inherited=!n.direct&&!!inherited&&n.signs.some(Boolean)
  n.count=describeTree(n.children,d&&isApplied(d)?n.tone:inherited)
  total+=n.count+Number(!!d)
 }
 return total
}
function setFold(row,open){
 const kids=row.nextElementSibling
 if(!kids?.classList.contains('pairedKids'))return
 kids.hidden=!open
 row.querySelectorAll('.fold').forEach(el=>el.setAttribute('aria-expanded',String(open)))
 if(!open&&selectedRow&&kids.contains(selectedRow))clearPair()
}
function togglePair(button){
 const row=button.closest('.pair')
 setFold(row,row.nextElementSibling.hidden)
}
function foldAll(open){
 document.querySelectorAll('.comparison .hasKids').forEach(row=>setFold(row,open))
}
function alignedRows(map,depth=[0,0]){
 let html=''
 for(const n of map.values()){
  if(diffPrefs.focus&&!n.direct&&!n.count)continue
  const d=n.op
  const index=diffRows.push(n)-1
  if(d)changeRows.push(index)
  const foldable=n.children.size&&(!diffPrefs.focus||n.count)
  const cells=n.names.map((name,i)=>{
   if(name===null)return '<div class="gapCell" aria-hidden="true"></div>'
   const fold=foldable?'<button class="fold" aria-label="Toggle branch" aria-expanded="true" onclick="togglePair(this)">'+icon('caret')+'</button>':'<span class="spacer"></span>'
   const tags=d||i===1?n.tags:[]
   const direct=tags.length>0
   const title=icon(n.folder?'folder':'file')+'<span>'+esc(name)+'</span>'
   const label=direct||n.inherited?btn(title,'pickPair('+index+')','nodeName'):foldable?btn(title,'togglePair(this)','nodeName'):'<span class="nodeName">'+title+'</span>'
   const badges=tags.map(t=>d?btn(t,'jump('+d.i+')','badge '+colourFor(t)):'<span class="badge New">New</span>').join('')
   const count=n.count? n.count+' change'+(n.count===1?'':'s'):d&&n.affected?n.affected+' file'+(n.affected===1?'':'s'):''
   return '<div class="treeLine '+(direct?'direct':n.inherited?'inherited':'')+'" style="--level:'+depth[i]+'">'+fold+label+
    (count?'<small class="subcount">'+count+'</small>':'')+badges+'</div>'
  })
  const classes=['pair aligned',foldable?'hasKids':'',n.tone==='Conflict'?'hasConflict':'',depth[0]===0?'driveRow':''].join(' ')
  html+='<div class="'+classes+'" id="pair'+index+'" data-tone="'+n.tone+'">'+cells[0]+'<div class="gutter" aria-hidden="true"></div>'+cells[1]+'</div>'
  if(foldable)html+='<div class="pairedKids">'+alignedRows(n.children,depth.map((x,i)=>x+Number(n.names[i]!==null)))+'</div>'
 }
 return html
}
function clearPair(){
 if(selectedRow){
  selectedRow.classList.remove('pinned')
  selectedRow.querySelector('.gutter').replaceChildren()
  selectedRow.querySelectorAll('button.nodeName').forEach(el=>el.setAttribute('aria-pressed','false'))
 }
 selectedRow=null
 if($('pathPair'))$('pathPair').textContent='Select a name to compare paths. Select a badge to review the change.'
}
function pickPair(index,reveal=false){
 const row=$('pair'+index),n=diffRows[index]
 if(!row||!n)return
 const clear=row===selectedRow&&!reveal
 clearPair()
 if(clear)return
 for(let parent=row.parentElement;parent?.classList.contains('pairedKids');parent=parent.parentElement){
  if(parent.hidden)setFold(parent.previousElementSibling,true)
 }
 selectedRow=row
 row.classList.add('pinned')
 row.querySelectorAll('button.nodeName').forEach(el=>el.setAttribute('aria-pressed','true'))
 const [src,dst]=n.fresh?[null,n.paths[1]]:n.paths
 const changed=src&&dst&&src!==dst&&!n.fresh&&(!n.op||isApplied(n.op))
 if(diffPrefs.connections&&changed)row.querySelector('.gutter').innerHTML='<svg class="connector" viewBox="0 0 44 20" fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="2"><path d="M2 10 C14 2 28 18 41 10 M33 6 L41 10 35 17"/></svg>'
 const path=p=>p?esc(win(p)):'—'
 $('pathPair').innerHTML='<b>From</b> <span>'+path(src)+'</span><b>To</b> <span>'+path(dst)+'</span>'+
 (n.op&&!isApplied(n.op)?'<b>Requested</b><span>'+path(n.op.to)+' · stays in place</span>':'')
 if(reveal)row.scrollIntoView({block:'center',inline:'nearest'})
}
function stepChange(dir){
 if(!changeRows.length)return
 const current=selectedRow?Number(selectedRow.id.slice(4)):(dir>0?-1:Infinity)
 const list=dir>0?changeRows:[...changeRows].reverse()
 pickPair(list.find(i=>dir*(i-current)>0)??list[0],true)
}
function diffOption(el,key){
 diffPrefs[key]=el.checked
 if(key==='focus'){draw();return}
 if(key==='inherited')$('diffBox').classList.toggle('tint',el.checked)
 if(key==='connections'&&selectedRow){
  const index=Number(selectedRow.id.slice(4))
  clearPair();pickPair(index)
 }
}
document.addEventListener('keydown',e=>{
 if(e.key==='Escape'&&selectedRow&&!$('modal').open)clearPair()
})
document.addEventListener('click',e=>{
 if(selectedRow&&e.target.closest('.comparison')&&!e.target.closest('button,input,label,summary,#pathPair,.minimap'))clearPair()
})
// Repeated clicks cycle through markers that share the same pixel on dense trees.
function jumpMarker(order,event){
 const strip=event.currentTarget.parentElement
 if(!event.detail){pickPair(changeRows[order],true);return}
 const bounds=strip.getBoundingClientRect()
 const y=event.clientY-bounds.top
 const nearby=changeRows.filter(i=>Math.abs((i+.5)*bounds.height/diffRows.length-y)<=5)
 const current=selectedRow?nearby.indexOf(Number(selectedRow.id.slice(4))):-1
 pickPair(current<0?changeRows[order]:nearby[(current+1)%nearby.length],true)
}
function diffView(){
 selectedRow=null;diffRows=[];changeRows=[]
 const tree=alignedTree()
 describeTree(tree)
 const markup=alignedRows(tree)
 const option=(key,label)=>'<label><input type="checkbox" '+(diffPrefs[key]?'checked ':'')+'onchange="diffOption(this,\''+key+'\')">'+label+'</label>'
 const markers=changeRows.map((i,order)=>{
  const n=diffRows[i]
  const text=esc(n.tags.join(' + ')+' · '+(n.paths[0]||n.paths[1]))
  return '<button title="'+text+'" aria-label="'+text+'" data-tone="'+n.tone+'" style="top:'+100*(i+.5)/diffRows.length+'%" onclick="jumpMarker('+order+',event)"></button>'
 }).join('')
 return '<section class="panel wide pad comparison">'+treeTabs()+
 '<div class="compareTools">'+btn('↑ Previous','stepChange(-1)')+btn('↓ Next','stepChange(1)')+btn('Expand all','foldAll(true)')+btn('Collapse all','foldAll(false)')+
 option('focus','Changes only')+option('inherited','Colour descendants')+option('connections','Connections')+
 '<details><summary>Legend</summary><div>'+['Move','Rename','New','Archive','Merge','Conflict','Recycle'].map(t=>'<span class="badge '+t+'">'+t+'</span>').join('')+'</div></details></div>'+
 '<div id="pathPair" aria-live="polite">Select a name to compare paths. Select a badge to review the change.</div>'+
 '<div class="diffFrame"><div id="diffBox" class="diffBox '+(diffPrefs.inherited?'tint':'')+'" tabindex="0" role="region" aria-label="Aligned folder comparison"><div class="pair diffHead"><b>Current</b><div class="gutter"></div><b>Proposed</b></div>'+
 (markup||'<p class="pad muted">No changes to display.</p>')+'</div><nav class="minimap" aria-label="Jump to change">'+markers+'</nav></div>'+
 '<p class="muted">Matching items share a row. Folders may repeat to align their contents. A blank cell marks an extra level or new folder.</p></section>'
}
