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
 // Pair by operation id and relative descendant path. Ancestors share a row by
 // both-side segments so extra levels stay blank, never by basename alone.
 function add(map,a,b,folder,op=null,signs=['',''],ident){
   const key=ident??JSON.stringify([a,b,op&&(op.id||op.i)])
   if(!map.has(key))map.set(key,{names:[a,b],folder,op,signs,children:new Map()})
   return map.get(key)
 }
 function place(from,to,op,files,changed,merged=false,had=[]){
   const opKey=op?'op:'+(op.id||op.i):''
   const paths=[from.split('/'),to.split('/')]
   const names=paths.map(p=>p.pop())
   let map=root
   for(let i=0;i<Math.max(...paths.map(p=>p.length));i++){
     const [a,b]=paths.map(p=>p[i]??null)
     const fresh=b&&!currentFolders.has(paths[1].slice(0,i+1).join('/').toLowerCase())
     const parent=add(map,a,b,true,null,['',fresh?'+':''])
     parent.fresh=!!fresh
     map=parent.children
   }
   const signs=changed?['−','+']:['','']
   const folder=byPath.get(from)?.kind!=='file'
   const top=add(map,...names,folder,op,merged?['−','']:signs,opKey||undefined)
   for(const [src,dst,moved] of files){
     let branch=top.children
     const parts=src.split('/'),target=dst.split('/')
     for(let j=0;j<parts.length;j++){
       const isFolder=j<parts.length-1
       const rel=parts.slice(0,j+1).join('/')
       const common=merged&&isFolder&&had.some(f=>f.startsWith(rel+'/'))
       const item=add(branch,parts[j],target[j],isFolder,null,moved?['−',common?'':'+']:['',''],opKey?opKey+':'+rel:undefined)
       if(!moved&&isFolder)item.signs=['','']
       branch=item.children
     }
   }
 }
 for(const d of data){
   const active=!d.block&&!['Excluded','Revision'].includes(d.status)
   const merge=active&&d.type==='Merge'
   const inv=mergeInventory(d)
   if(atTarget(d))place(d.to,d.to,null,inv.map(f=>[f,f,false]),false,false,inv)
   const plan=merge?mergePlan(d):null
   let k=0
   const files=[],retained=[]
   for(const f of filesOf(d)){
     if(plan?.left.includes(f)){retained.push([f,f,false]);continue}
     if(plan?.skipped?.includes(f))continue
     const renamed=merge&&inv.some(x=>x.toLowerCase()===f.toLowerCase())
     files.push([f,renamed?plan.renamed[k++]:f,active])
   }
   if(retained.length)place(d.from,d.from,null,retained,false,false,inv)
   place(d.from,active?d.to:d.from,d,files,active,merge,inv)
 }
 return root
}
function togglePair(button){
 const row=button.closest('.pair')
 const kids=row.nextElementSibling
 kids.hidden=!kids.hidden
 row.querySelectorAll('.fold').forEach(el=>el.setAttribute('aria-expanded',String(!kids.hidden)))
}
// ponytail: render the whole aligned tree; virtualise around ~200k nodes if Diff gets slow.
function alignedRows(map,depth=[0,0]){
 return [...map.values()].map(n=>{
   const d=n.op
   const badge=d?(d.status==='Excluded'?'Excluded':d.status==='Revision'?'Returned':d.block?'Blocked':d.type):''
   const cells=n.names.map((name,i)=>{
     if(name===null)return '<div class="gapCell" aria-hidden="true"></div>'
     const sign=n.signs[i]
     const fold=n.children.size?'<button class="fold" aria-label="Toggle branch" aria-expanded="true" onclick="togglePair(this)">'+icon('caret')+'</button>':'<span class="spacer"></span>'
     const tags=d?(badge===d.type?actionNames(d):[badge]):i===1&&n.fresh?['New']:[]
     const text=icon(n.folder?'folder':'file')+'<span>'+esc(name)+'</span>'+tags.map(t=>'<span class="badge '+(['Blocked','Excluded','Returned'].includes(t)?'hold':t)+'">'+t+'</span>').join('')
     const label=d?btn(text,'jump('+d.i+')','nodeName'):n.children.size?btn(text,'togglePair(this)','nodeName'):'<span class="nodeName">'+text+'</span>'
     return '<div style="--level:'+depth[i]+'" class="treeLine '+(sign==='+'?'added':sign?'removed':'')+'"><strong>'+sign+'</strong>'+fold+label+'</div>'
   }).join('')
   const children=n.children.size?'<div>'+alignedRows(n.children,depth.map((x,i)=>x+Number(n.names[i]!==null)))+'</div>':''
   return '<div class="pair aligned '+(depth[0]===0?'driveRow':'')+'">'+cells+'</div>'+children
 }).join('')
}
function diffView(){
 return '<section class="panel wide pad comparison">'+treeTabs()+
 '<p class="muted">Matching items share a row. A blank cell marks an extra folder level. Select a labelled item to review it.</p>'+
 '<div class="diffBox" tabindex="0" role="region" aria-label="Aligned folder comparison"><div class="pair diffHead"><b>Current <span class="minus">− Old location</span></b><b>Proposed <span class="plus">+ New location</span></b></div>'+alignedRows(alignedTree())+'</div>'+
 '<p class="muted">Folders can appear again to keep their contents aligned. A minus means the item leaves that path. No files are deleted.</p></section>'
}
