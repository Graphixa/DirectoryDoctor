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
   // Only align through extra levels if those levels are entirely new.
   // Existing parents must keep their own children and fold controls.
   const [src,dst]=paths.map(p=>p.join('/').toLowerCase())
   const extra=paths[1].slice(0,paths[0].length+1).join('/').toLowerCase()
   const nested=dst.startsWith(src+'/')&&!currentFolders.has(extra)
   const split=changed&&!newOnly&&(merged||src!==dst&&!nested)
   function container(parts){
    let map=root,path=''
    for(const name of parts){
     path=path?path+'/'+name:name
     const fresh=!currentFolders.has(path.toLowerCase())
     const parent=add(map,fresh?null:name,name,true,null,['',fresh?'+':''])
     const create=fresh&&creations.get(path.toLowerCase())
     if(create&&!placed.has(create)){parent.op=create;placed.add(create)}
     parent.paths=[fresh?null:path,path]
     parent.fresh=fresh
     map=parent.children
    }
    return map
   }
   const folder=byPath.get(from)?.kind!=='file'
   if(newOnly&&placed.has(op))return
   const signs=changed?['−','+']:['','']
   const identity=newOnly?JSON.stringify([null,names[1],null]):opKey||undefined
   let branches
   if(split){
     const src=container(paths[0])
     add(src,names[0],null,folder,op,signs,identity+':0')
     branches=[src,container(paths[1])]
   }else branches=[container(paths[1])]
   function pair(maps,a,b,isFolder,operation,signs,identity,locations){
    if(!split){
     const item=add(maps[0],a,b,isFolder,operation,signs,identity)
     item.paths=locations
     return [item]
    }
    const ends=maps.map((map,i)=>{
     const name=i?b:a
     // Merges can retain contents at source or reuse a destination.
     const existing=merged&&map.get(JSON.stringify([name,name,null]))
     const item=existing||add(map,i?null:a,i?b:null,isFolder,operation,signs,identity+':'+i)
     Object.assign(item,{side:i,paths:locations,op:operation,signs})
     return item
    })
    ends[0].peer=ends[1]
    ends[1].peer=ends[0]
    return ends
   }
   const tops=pair(branches,newOnly?null:names[0],names[1],folder,op,signs,identity,[newOnly?null:from,to])
   if(newOnly){placed.add(op);tops[0].op=op;tops[0].fresh=true}
   for(const top of tops)top.affected=files.length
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
     let branch=tops.map(t=>t.children)
     const parts=src.split('/'),target=dst.split('/')
     for(let j=0;j<parts.length;j++){
       const isFolder=empty||j<parts.length-1
       const rel=parts.slice(0,j+1).join('/')
       const common=merged&&isFolder&&had.some(f=>f.startsWith(rel+'/'))
       const locations=[from+'/'+rel,to+'/'+target.slice(0,j+1).join('/')]
       const items=pair(branch,parts[j],target[j],isFolder,null,moved?['−',common?'':'+']:['',''],opKey?opKey+':'+rel:undefined,locations)
       covered.add(locations[0])
       branch=items.map(t=>t.children)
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
 const total=new Set()
 for(const n of map.values()){
  const d=n.op
  n.tags=d?(d.status==='Excluded'?['Excluded']:d.status==='Revision'?['Returned']:d.block?['Conflict']:actionNames(d)):n.fresh?['New']:[]
  n.tone=colourFor(n.tags[0]||inherited)
  n.direct=!!d||n.fresh
  n.inherited=!n.direct&&!!inherited&&n.signs.some(Boolean)
  const changes=describeTree(n.children,d&&isApplied(d)?n.tone:inherited)
  n.count=changes.size
  for(const change of changes)total.add(change)
  if(d)total.add(d)
 }
 return total
}
function setFold(row,open,batch=false){
 const kids=row.nextElementSibling
 if(!kids?.classList.contains('pairedKids'))return
 kids.hidden=!open
 row.querySelectorAll('.fold').forEach(el=>el.setAttribute('aria-expanded',String(open)))
 if(batch)return
 if(selectedRow&&!open&&kids.querySelector('.pinned'))clearPair()
 else if(selectedRow)connectPair()
}
function togglePair(button){
 const row=button.closest('.pair')
 setFold(row,row.nextElementSibling.hidden)
}
function foldAll(open){
 document.querySelectorAll('.comparison .hasKids').forEach(row=>setFold(row,open,true))
 if(!open)clearPair()
 else connectPair()
}
function alignedRows(map,depth=[0,0]){
 let html=''
 for(const n of map.values()){
  if(diffPrefs.focus&&!n.direct&&!n.count)continue
  const d=n.op
  const index=diffRows.push(n)-1
  n.index=index
  if(d&&n.side!==1)changeRows.push(index)
  const foldable=n.children.size&&(!diffPrefs.focus||n.count)
  const cells=n.names.map((name,i)=>{
   if(name===null)return '<div class="gapCell" aria-hidden="true"></div>'
   const fold=foldable?'<button class="fold" aria-label="Toggle branch" aria-expanded="true" onclick="togglePair(this)">'+icon('caret')+'</button>':'<span class="spacer"></span>'
   const endpoint=n.side===undefined||n.side===i
   const tags=endpoint&&(d||i===1)?n.tags:[]
   const direct=tags.length>0
   const title=icon(n.folder?'folder':'file')+'<span>'+esc(name)+'</span>'
   const label=direct||endpoint&&n.inherited?btn(title,'pickPair('+index+')','nodeName'):foldable?btn(title,'togglePair(this)','nodeName'):'<span class="nodeName">'+title+'</span>'
   const badges=tags.map(t=>d?btn(t,'jump('+d.i+')','badge '+colourFor(t)):'<span class="badge New">New</span>').join('')
   const count=n.count? n.count+' change'+(n.count===1?'':'s'):d&&n.affected?n.affected+' file'+(n.affected===1?'':'s'):''
   return '<div class="treeLine '+(direct?'direct':endpoint&&n.inherited?'inherited':'')+'" style="--level:'+depth[i]+'">'+fold+label+
    (count?'<small class="subcount">'+count+'</small>':'')+badges+'</div>'
  })
  const classes=['pair aligned',foldable?'hasKids':'',n.tone==='Conflict'?'hasConflict':'',depth[0]===0?'driveRow':''].join(' ')
  html+='<div class="'+classes+'" id="pair'+index+'" data-tone="'+n.tone+'">'+cells[0]+'<div class="gutter" aria-hidden="true"></div>'+cells[1]+'</div>'
  if(foldable)html+='<div class="pairedKids">'+alignedRows(n.children,depth.map((x,i)=>x+Number(n.names[i]!==null)))+'</div>'
 }
 return html
}
function clearPair(){
 for(const row of document.querySelectorAll('.comparison .pinned')){
  row.classList.remove('pinned')
  row.querySelector('.gutter').replaceChildren()
  row.querySelectorAll('button.nodeName').forEach(el=>el.setAttribute('aria-pressed','false'))
 }
 selectedRow=null
 if($('pathPair'))$('pathPair').textContent='Select a name to compare paths. Select a badge to review the change.'
}
function connectPair(){
 if(!selectedRow?.isConnected||!diffPrefs.connections)return
 const n=diffRows[Number(selectedRow.id.slice(4))]
 if(!n.paths[0]||n.paths[0]===n.paths[1]||n.fresh||n.op&&!isApplied(n.op))return
 const lane=selectedRow.querySelector('.gutter')
 const target=n.peer?$('pair'+n.peer.index).querySelector('.gutter'):lane
 const centre=el=>{const r=el.getBoundingClientRect();return r.top+r.height/2}
 const delta=centre(target)-centre(lane)
 const h=Math.abs(delta)+20,y=10-Math.min(0,delta),end=y+delta
 lane.innerHTML=`<svg class="connector" style="top:calc(50% - ${y}px);height:${h}px" viewBox="0 0 44 ${h}" preserveAspectRatio="none" fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="2"><path d="M2 ${y} C27 ${y} 17 ${end} 41 ${end} M34 ${end-5} L41 ${end} 34 ${end+5}"/></svg>`
}
window.addEventListener('resize',connectPair)
function revealEndpoint(index){
 $('pair'+index).scrollIntoView({block:'center',inline:'nearest'})
}
function pickPair(index,reveal=false){
 const row=$('pair'+index),item=diffRows[index]
 if(!row||!item)return
 const clear=row.classList.contains('pinned')&&!reveal
 clearPair()
 if(clear)return
 const n=item.side===1?item.peer:item
 for(const entry of n.peer?[n,n.peer]:[n]){
  const end=$('pair'+entry.index)
  for(let parent=end.parentElement;parent?.classList.contains('pairedKids');parent=parent.parentElement){
   if(parent.hidden)setFold(parent.previousElementSibling,true)
  }
  end.classList.add('pinned')
  end.querySelectorAll('button.nodeName').forEach(el=>el.setAttribute('aria-pressed','true'))
 }
 selectedRow=$('pair'+n.index)
 connectPair()
 const [src,dst]=n.fresh?[null,n.paths[1]]:n.paths
 const path=p=>p?esc(win(p)):'—'
 $('pathPair').innerHTML='<b>From</b> <span>'+path(src)+'</span><b>To</b> <span>'+path(dst)+'</span>'+
 (n.op&&!isApplied(n.op)?'<b>Requested</b><span>'+path(n.op.to)+' · stays in place</span>':'')
 if(n.peer)$('pathPair').innerHTML+='<div class="pathLinks">'+btn('Show source','revealEndpoint('+n.index+')')+btn('Show destination','revealEndpoint('+n.peer.index+')')+'</div>'
 if(reveal)revealEndpoint(index)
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
 '<p class="muted">Matching paths share a row. Select a moved item to trace it between folders.</p></section>'
}
