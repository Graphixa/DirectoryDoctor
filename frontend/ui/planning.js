const defaultBrief='Organise the scanned directory by purpose. Reuse suitable folders, group related loose files and simplify inconsistent names. Prefer clear names and at most three folder levels where practical. Preserve extensions, access boundaries and historical records. Leave ambiguous items alone. Propose a coherent first batch of up to 20 changes with a reason for each.'
// Planning packages contain an allowlist of metadata only. Never serialise workspace or provider settings.
const planPrefs={format:'md',mode:'Consultative',intensity:'Conservative',files:'Names',sizes:false,dates:false,hidden:false,exclude:'',goal:''}
function packagePanel(){
 const select=(id,label,options)=>'<label>'+label+'<select id="'+id+'" onchange="setPref(this)">'+options.map(([key,name])=>'<option value="'+key+'"'+(planPrefs[id]===key?' selected':'')+'>'+name+'</option>').join('')+'</select></label>'
 const choices=values=>values.map(v=>[v,v])
 const toggle=(id,name)=>'<label class="tick"><input type="checkbox" id="'+id+'" onchange="setPref(this)" '+(planPrefs[id]?'checked':'')+'>'+name+'</label>'
 return '<section class="panel pad package"><h2>AI planning</h2>'+
 '<p>'+esc(defaultBrief)+'</p>'+
 select('intensity','Planning style',choices(['Conservative','Comprehensive','Custom']))+
 '<label>Extra context (optional)<textarea id="llmGoal" rows="3" maxlength="4000" placeholder="For example, focus on Management and leave payroll alone." oninput="planPrefs.goal=this.value;queuePreview()">'+esc(planPrefs.goal)+'</textarea></label>'+
 select('files','File visibility',choices(['Names','Masked names','Folders only']))+
 '<p class="muted">File sizes and modified dates apply to exports only.</p>'+
 '<label>Exclude branches by relative path, one per line<textarea id="exclude" rows="2" placeholder="Management/HR/Private" oninput="setPref(this)">'+esc(planPrefs.exclude)+'</textarea></label>'+
 '<div class="flex wrap">'+toggle('sizes','File sizes')+toggle('dates','Modified dates')+toggle('hidden','Hidden entries')+'</div>'+
 '<p class="muted">No file contents or absolute root paths. Hidden filtering uses available attributes and dot names. Excluding children does not prevent moving their parent.</p>'+
 '<p id="summary" role="status"></p><details><summary>Preview package</summary><pre id="treeJson"></pre></details>'+
 llmAsk()+
 '<h3>Export AI planning package</h3><p>Export directory tree data, instructions, schema and an example. Review names before sharing.</p>'+
 select('format','Export format',[['md','Markdown · Recommended'],['json','JSON'],['zip','ZIP archive']])+
 select('mode','External conversation',choices(['Consultative','Automatic']))+
 '<div class="flex wrap">'+btn('Export package','savePackage()','green')+btn('Copy text','copyPackage()')+'</div><p id="packageStatus" role="status"></p>'+
 '<details><summary>Reference files</summary>'+btn('Download schema','download(1)')+btn('Example plan','download(2)')+(data.some(d=>d.note)?btn('Download requested changes','downloadNotes()'):'')+'</details></section>'
}
let previewTimer
function queuePreview(){clearTimeout(previewTimer);previewTimer=setTimeout(updatePreview,250)}
function setPref(el){planPrefs[el.id]=el.type==='checkbox'?el.checked:el.value;queuePreview()}
function packageExample(){
 return {schemaVersion:'0.2',snapshotId:'EXAMPLE',id:'example',operations:[
 {id:'one',revision:1,decision:'pending',action:'create',targetIds:['fresh'],destinationParentId:'ROOT',newName:'People'},
 {id:'two',revision:1,decision:'pending',action:'move',targetIds:['SOURCE'],destinationParentId:'fresh',dependsOn:['one']}]}
}
function buildPacket(){
 const p=planPrefs
 if(!snapshotId||!nodes.length)throw Error('Scan a folder first.')
 const norm=s=>s.trim().replaceAll('\\','/').replace(/^\/+|\/+$/g,'').toLowerCase()
 const excludes=new Set(p.exclude.split('\n').map(norm).filter(Boolean))
 const match=new Set(),skip=new Set(),rows=[],lines=[]
 const children=new Map()
 for(const n of nodes){
   const key=n.parentId||''
   if(!children.has(key))children.set(key,[])
   children.get(key).push(n)
   const path=norm(n.path)
   if(excludes.has(path))match.add(path)
   const name=n.name||base(n.path)
   if(excludes.has(path)||(!p.hidden&&(name.startsWith('.')||n.attrs?.some(a=>a.toLowerCase()==='hidden'))))skip.add(n.id)
 }
 if(match.size!==excludes.size)throw Error('An exclusion did not match. Use the full relative path including the root folder.')
 const stack=(children.get('')||[]).map(n=>[n,0]).reverse()
 let files=0
 while(stack.length){
   const [n,depth]=stack.pop()
   const file=n.kind==='file'
   if(skip.has(n.id)||!['drive','folder','file'].includes(n.kind)||file&&p.files==='Folders only')continue
   if(file)files++
   const name=file&&p.files==='Masked names'?'File-'+n.id:n.name||base(n.path)
   const item={id:n.id,parentId:n.parentId||null,kind:n.kind,name}
   if(file&&p.sizes&&n.size!=null)item.size=n.size
   if(p.dates&&n.modTime)item.modTime=n.modTime
   rows.push(item)
   lines.push('  '.repeat(depth)+'['+item.id+'] '+JSON.stringify(name)+(file?'':'/')+(item.size!=null?' '+item.size+' B':'')+(item.modTime?' '+item.modTime:''))
   const sub=children.get(n.id)||[]
   for(let i=sub.length-1;i>=0;i--)stack.push([sub[i],depth+1])
 }
 if(!rows.length)throw Error('No entries are visible. Check scope and exclusions.')
 const examplePlan=packageExample()
 const instructions=guide+' '+(p.mode==='Consultative'?'Discuss recommendations first and wait for agreement before generating JSON.':'Generate JSON immediately.')+' Some entries may be withheld. Never infer missing names.'
 const style={Conservative:'Prioritise high-confidence fixes and minimise disruption.',Comprehensive:'Review every branch for structural improvements, including useful merges.',Custom:'Prioritise the extra context. Without it use conservative judgement.'}[p.intensity]
 const goal=[defaultBrief,p.intensity+' · '+style,p.goal.trim()&&'Extra context: '+p.goal.trim()].filter(Boolean).join('\n')
 const packet={format:'DirectoryDoctor AI planning package',packageVersion:'1.0',snapshotId,instructions,goal,nodes:rows,planSchema:planningSchema,examplePlan}
 const tree=lines.join('\n')
 const md=['# DirectoryDoctor AI planning package 1.0',instructions,'## Goal',goal,'## Snapshot ID',snapshotId,'## Directory tree (quoted names, folders end in /)',tree.split('\n').map(s=>'    '+s).join('\n'),'## Example only',pretty(examplePlan),'## Plan schema',pretty(planningSchema)].join('\n\n')
 const parts={'START_HERE.md':instructions+'\n\nRead USER_PREFERENCES.md, directory-tree.txt and plan.schema.json. Snapshot ID '+snapshotId,'USER_PREFERENCES.md':goal,'directory-tree.txt':tree,'snapshot.json':pretty({snapshotId,nodes:rows}),'plan.schema.json':pretty(planningSchema),'OPERATIONS.md':guide,'example.plan.json':pretty(examplePlan),'manifest.json':pretty({snapshotId,packageVersion:'1.0',schemaVersion:'0.2'})}
 const text=p.format==='json'?pretty(packet):p.format==='zip'?Object.entries(parts).map(([k,v])=>'## '+k+'\n'+v).join('\n\n'):md
 return {rows,files,parts,text,goal}
}
function updatePreview(){
 if(!$('treeJson'))return
 try{
 const {rows,files,text}=buildPacket()
 $('treeJson').textContent=text
 $('summary').textContent=(rows.length-files)+' folders · '+files+' files · Export estimate ~'+Math.ceil(text.length/4).toLocaleString()+' tokens · '+Math.ceil(new Blob([text]).size/1024)+' KiB of text'
 }catch(e){$('treeJson').textContent='';$('summary').textContent=e.message}
}
async function copyPackage(){
 try{await navigator.clipboard.writeText(buildPacket().text);$('packageStatus').textContent='Package text copied.'}
 catch(e){$('packageStatus').textContent=e.message}
}
// ZIP store method, UTF-8 names, fixed date. The archive is an export only.
function zipPackage(parts){
 const bytes=s=>new TextEncoder().encode(s), files=[],directory=[]
 const header=(...fields)=>new Uint8Array(fields.flatMap(([value,len])=>Array.from({length:len},(_,i)=>value>>>(8*i)&255)))
 let offset=0,size=0
 for(const [name,value] of Object.entries(parts)){
   const key=bytes(name),body=bytes(value)
   let crc=-1
   for(const byte of body){crc^=byte;for(let i=0;i<8;i++)crc=(crc>>>1)^((crc&1)?0xedb88320:0)}
   const shared=[[20,2],[2048,2],[0,2],[0,2],[33,2],[~crc,4],[body.length,4],[body.length,4],[key.length,2],[0,2]]
   const local=header([0x04034b50,4],...shared)
   const index=header([0x02014b50,4],[20,2],...shared,[0,2],[0,2],[0,2],[0,4],[offset,4])
   directory.push(index,key);files.push(local,key,body)
   offset+=local.length+key.length+body.length;size+=index.length+key.length
 }
 const count=directory.length/2
 return new Blob([...files,...directory,header([0x06054b50,4],[0,2],[0,2],[count,2],[count,2],[size,4],[offset,4],[0,2])],{type:'application/zip'})
}
function savePackage(){
 try{
 const {text,parts}=buildPacket()
 const link=document.createElement('a')
 link.href=URL.createObjectURL(planPrefs.format==='zip'?zipPackage(parts):new Blob([text],{type:'text/plain;charset=utf-8'}))
 link.download='DirectoryDoctor-planning.'+planPrefs.format
 link.click();setTimeout(()=>URL.revokeObjectURL(link.href),2000)
 }catch(e){$('packageStatus').textContent=e.message}
}
