// Local comparisons never enter a planning packet or become merge decisions.
let comparison=null
function comparisonKey(){
 return JSON.stringify([snapshotId,planPrefs.hidden,planPrefs.exclude,planPrefs.files])
}
function currentCheck(){
 return comparison?.key===comparisonKey()?comparison:null
}
function duplicatePanel(){
 const c=currentCheck()
 const results=c?.report
 const list=results?results.pairs.map(pair=>duplicatePreview(c.files.get(pair.a),c.files.get(pair.b),pair.older)).join(''):''
 return '<section class="panel pad"><h2>Exact duplicates</h2><p class="muted">Optional local check. Reads visible files of matching size. Skips empty files, links and recognised cloud placeholders. Synced files may download. No file contents or fingerprints go to AI.</p>'+
 (c?.busy?'<p role="status">Comparing files locally…</p>':btn('Check exact duplicates','compareFiles()'))+
 (c?.error?'<p class="warn">'+esc(c.error)+'</p>':'')+
 (results?'<p>'+(c.target?'Last merge pair':'Visible scan')+' · '+results.checked+' files hashed · '+results.skipped+' skipped · '+results.pairs.length+' exact matches</p><div class="duplicateList">'+list+'</div>':'')+'</section>'
}
function duplicatePreview(a,b,older){
 const line=(n,label)=>'<p><b>'+label+'</b> · '+esc(n.path)+'<br><small>Modified '+esc(n.modTime||'unknown')+'</small></p>'
 const title='<div class="duplicate"><b>Byte-for-byte match</b> · '+a.size.toLocaleString()+' bytes'
 if(!older)return title+line(a,'Copy A')+line(b,'Copy B')+'No clear older copy. Keep both for review.</div>'
 return title+line(older===a.id?b:a,'Keep')+line(older===a.id?a:b,'Recycle Bin preview')+
 '<small>Based on last modification. Check record retention and folder purpose. Preview only, no deletion or merge decision.</small></div>'
}
function mergeComparison(d,f,i){
 if(!workspace.native)return ' Contents may differ.'
 const c=currentCheck()
 const from=(d.from+'/'+f).toLowerCase(),to=(d.to+'/'+f).toLowerCase()
 const a=c?.paths?.get(from),b=c?.paths?.get(to)
 const pair=a&&b&&c.report?.pairs.find(p=>[p.a,p.b].includes(a.id)&&[p.a,p.b].includes(b.id))
 const groupA=a&&c?.groups?.get(a.id),groupB=b&&c?.groups?.get(b.id)
 const related=groupA&&groupB&&groupA===groupB
 const result=pair?duplicatePreview(a,b,pair.older):related?'Both match another copy. Compare this pair before deciding.':c?.target===from+'|'+to?
  esc(c.error||(c.busy?'Comparing…':c.report?.skipped?'Comparison unavailable.':'No exact match.')):'Contents unverified.'
 return '<div>'+result+'</div>'+(c?.busy?'':btn('Compare bytes locally','compareFiles('+i+')'))
}
async function compareFiles(index){
 if(!workspace.native||currentCheck()?.busy)return
 const d=data[idx],scoped=index!==undefined
 const state=comparison={key:comparisonKey(),busy:true}
 try{
  const visible=new Set(visibleTree().rows.filter(n=>n.kind==='file').map(n=>n.id))
  let files=nodes.filter(n=>visible.has(n.id))
  if(scoped){
   const f=filesOf(d)[index]
   const paths=[d.from,d.to].map(path=>(path+'/'+f).toLowerCase())
   state.target=paths.join('|')
   files=files.filter(n=>paths.includes(n.path.toLowerCase()))
   if(files.length!==2||new Set(files.map(n=>n.path.toLowerCase())).size!==2)throw Error('Both paths must be visible and unambiguous. Check privacy settings.')
  }
  if(!files.length)throw Error('No files visible. Check file visibility and exclusions.')
  state.files=new Map(files.map(n=>[n.id,n]))
  state.paths=new Map(files.map(n=>[n.path.toLowerCase(),n]))
  draw()
  state.report=await api('POST','/api/duplicates',{snapshotId,scope:[...state.files.keys()]})
  state.groups=new Map()
  for(const pair of state.report.pairs){
   state.groups.set(pair.a,pair.a);state.groups.set(pair.b,pair.a)
  }
 }catch(e){state.error=e.message}
 finally{
  state.busy=false
  if(currentCheck()===state&&((page===4&&step===0)||(page===0&&data[idx]===d&&atTarget(d))))draw()
 }
}
