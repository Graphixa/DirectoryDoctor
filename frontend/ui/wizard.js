// A draft belongs to a snapshot. Navigation never commits a review.
let step=0,method='external'
const stages=['Select directory','Preferences','Generate','Validate']
const styles=['Conservative','Balanced','Comprehensive','Custom']
const names=['Preserve existing style','Sentence case','Title Case','kebab-case','snake_case']
const visibility=['Names','Masked names','Folders only']
const options={intensity:styles,depth:['1','2','3','4','5','6'],naming:names,files:visibility,mode:['Consultative','Automatic'],format:['md','json','zip']}
const factory={...planPrefs}
function readLocal(key,fallback){
 try{return JSON.parse(localStorage.getItem('dd.'+key))??fallback}catch{return fallback}
}
function saveLocal(key,value){
 try{localStorage.setItem('dd.'+key,JSON.stringify(value));return true}catch{return false}
}
function cleanPrefs(value){
 const out={...factory}
 for(const [k,v] of Object.entries(factory)){
  const x=value?.[k]
  if(typeof x===typeof v&&(!options[k]||options[k].includes(x)))out[k]=typeof x==='string'?x.slice(0,4000):x
 }
 return out
}
let defaults=cleanPrefs(readLocal('defaults',{})), settingsDraft={...defaults}
Object.assign(planPrefs,defaults)
const templates=[
 ['General clean-up',{}],
 ['Business directory',{intensity:'Balanced',goal:'Group by department and function. Preserve confidential boundaries.'}],
 ['Document library',{goal:'Separate masters, published copies and historical versions.'}],
 ['Downloads',{intensity:'Balanced',goal:'Group loose downloads by purpose and file type.'}],
 ['Photography',{goal:'Group photos by event and date when evident from their names.'}]
]
const saved=readLocal('profiles',[])
const profiles=Array.isArray(saved)?saved.filter(p=>typeof p?.name==='string').map(p=>({name:p.name,prefs:cleanPrefs(p.prefs)})):[]
let recent=readLocal('recent',[])
recent=Array.isArray(recent)?recent.filter(p=>typeof p==='string').slice(0,4):[]
function rememberDirectory(path){
 if(!path||!preferences.history)return
  recent=[path,...recent.filter(p=>p!==path)].slice(0,8);saveLocal('recent',recent)
}
function resetPlanning(){
 method=workspace.native&&llm.hasKey?'ai':'external'
 readId++;candidate=null;proposal=null;repair=null;draft='';generationMessage='';step=0
 Object.assign(planPrefs,defaults)
}
function goStep(n){
 if(n&&(!nodes.length||!snapshotId||workspace.scan?.running))return
 if(n===3&&!proposal&&!candidate&&!repair)return
 page=4;step=n;draw()
}
function finishWizard(){
 if(page===4&&step===2)goStep(3)
 else if(page!==4&&step===2)step=3
 else if(page===4&&step===0)draw()
}
function chooseMethod(m){method=m;goStep(2)}
function wizard(){
 const ready=!!(snapshotId&&nodes.length&&!workspace.scan?.running)
 const available=!!(proposal||candidate||repair)
 const bar=stages.map((label,i)=>'<button '+(step===i?'aria-current="step" ':'')+((i&&!ready)||(i===3&&!available)?'disabled ':'')+'onclick="goStep('+i+')"><span>'+(i+1)+'</span>'+label+'</button>').join('')
 $('app').innerHTML='<div class="flow"><div class="flex"><h1>Plan</h1><small class="push">'+(generating?'Generating…':available?'Proposal available':workspace.native?'Local workspace':'Demo workspace')+'</small></div><nav class="steps">'+bar+'</nav>'+[directoryStep,preferencesStep,generateStep,validateStep][step]()+'</div>'
 if($('json'))$('json').value=draft
 if(step===3&&candidate)showValid(candidate)
 refreshBrief(planPrefs);updatePreview();renderGeneration()
}
function directoryStep(){
 const demo='<section class="panel pad"><h2>Explore a sample directory</h2><p class="muted">Use the demo snapshot to practise importing and reviewing changes. Local scans and connected AI are available in the desktop app.</p><div class="row root">'+icon('folder')+' Shared drives</div></section>'
 const files=nodes.filter(n=>n.kind==='file').length
 const ready=snapshotId&&nodes.length&&!workspace.scan?.running&&!(workspace.native&&typeof scanPaths==='function'&&scanPaths().length&&!sameScan(scanPaths(),(workspace.roots&&workspace.roots.length)?workspace.roots.map(r=>r.path):(workspace.root?[workspace.root]:[])))
 const history=workspace.native&&preferences.history&&recent.length?'<section class="panel pad"><div class="flex"><h2>Recent directories</h2>'+btn('Clear history',"recent=[];saveLocal('recent',[]);draw()",'plain push')+'</div>'+recent.map((p,i)=>'<button class="recent" onclick="startScan(recent['+i+'])">'+icon('folder')+esc(p)+'</button>').join('')+'</section>':''
 return '<div class="wizardGrid"><div class="settingsStack">'+(workspace.native?scanPanel():demo)+(workspace.native&&ready?duplicatePanel():'')+history+'</div><section class="panel pad"><h2>Scan summary</h2>'+
    (ready?metrics([[nodes.length-files,'Folders'],[files,'Files']])+'<p class="muted">Scan metadata · '+Math.ceil(new Blob([JSON.stringify(nodes.map(n=>[n.id,n.parentId,n.name||base(n.path),n.kind]))]).size/1024).toLocaleString()+' KiB</p><p class="muted">Only names and metadata are scanned. Nothing changes during planning.</p>'+btn('Continue →','goStep(1)','green')+
 (workspace.native&&llm.hasKey?'<hr><h3>Use current preferences</h3><p class="muted">Send visible names, IDs, hierarchy and current planning context to '+esc(llm.baseURL||llmDefaultBase(llm.provider))+' using '+esc(llm.model)+' · '+esc(planPrefs.files)+' · '+esc(planPrefs.intensity)+'. API charges may apply.</p>'+btn('Quick plan',"chooseMethod('ai');generatePlan()"):''):'<p class="muted">Choose a directory to see its contents here.</p>')+'</section></div>'
}
function metrics(pairs){
 return '<div class="metrics">'+pairs.map(([n,label])=>'<div><strong>'+n.toLocaleString()+'</strong>'+(['Merge','Move','Rename','New','Archive'].includes(label)?'<span class="badge '+label+'">'+label+'</span>':esc(label))+'</div>').join('')+'</div>'
}
function field(key,label,values=options[key],config=false){
 const source=config?settingsDraft:planPrefs
 const update='setPref(this,'+config+')'
 const attrs=' id="'+key+'" onchange="'+update+'"'
 if(typeof source[key]==='boolean')return '<label class="tick"><input type="checkbox"'+attrs+(source[key]?' checked':'')+'>'+label+'</label>'
 if(!values)return '<label>'+label+'<textarea rows="3" maxlength="4000" id="'+key+'" oninput="'+update+'">'+esc(source[key])+'</textarea></label>'
 return '<label>'+label+'<select'+attrs+'>'+values.map(v=>'<option value="'+esc(v)+'"'+(source[key]===v?' selected':'')+'>'+esc(({md:'Markdown',zip:'ZIP archive',json:'JSON'})[v]||v)+'</option>').join('')+'</select></label>'
}
function preferenceFields(config){
 const f=(key,label)=>field(key,label,options[key],config)
 const p=config?settingsDraft:planPrefs
 const custom='<div id="strategyField"'+(p.intensity==='Custom'?'':' hidden')+'>'+f('strategy','Custom planning instructions')+'<small id="strategyHelp"></small></div>'
 return f('intensity','Planning style')+custom+'<div class="pairPrefs">'+f('depth','Preferred folder depth')+f('naming','Naming convention')+'</div>'+
 f('merges','Suggest merging folders')+f('renames','Suggest file renames')+f('archives','Suggest archiving')+f('preserve','Preserve folder names where practical')+f('duplicates','Flag possible duplicates by name')+
 '<details'+(config?' open':'')+'><summary>Advanced options · Privacy</summary>'+f('files','File visibility')+f('exclude','Excluded paths, one per line including the root')+f('hidden','Include hidden entries')+f('sizes','Export file sizes')+f('dates','Export modified dates')+'<p class="muted">Exclusions hide entries from AI. Moving a parent still affects its contents.</p></details>'
}
function defaultsPanel(){
 return '<section class="panel pad"><h2>Planning defaults</h2>'+preferenceFields(true)+btn('Save defaults','saveDefaults()','green')+'<p id="saved" role="status"></p></section>'
}
function saveDefaults(){
 if(missingStrategy(settingsDraft)){$('saved').textContent='Enter custom instructions before saving.';$('strategy').focus();return}
 defaults=cleanPrefs(settingsDraft)
 const ok=saveLocal('defaults',defaults)
 $('saved').textContent=ok?'Saved for new scans. Choose Saved defaults in Preferences to apply now.':'Local storage unavailable.'
}
function preferencesStep(){
 return '<div class="exchange"><section class="panel pad"><h2>Organisation preferences</h2><p class="muted">These guide the model. Check its recommendations in Review.</p>'+preferenceFields(false)+'</section><div class="settingsStack"><section class="panel pad"><h2>Planning profile</h2>'+
 '<label>Apply a profile<select onchange="applyProfile(this.value)"><option value="">Current preferences</option><option value="defaults">Saved defaults</option>'+templates.map(([name],i)=>'<option value="t'+i+'">'+name+'</option>').join('')+profiles.map((p,i)=>'<option value="p'+i+'">'+esc(p.name)+'</option>').join('')+'</select></label>'+
 field('goal','Extra context (optional)')+'<details><summary>Save or share a profile</summary><p>Includes context and exclusions. Check for private details before sharing.</p><input id="profileName" placeholder="Profile name" aria-label="Profile name" maxlength="80"><div class="flex wrap">'+btn('Save profile','saveProfile(false)')+btn('Export profile','saveProfile(true)')+'</div><label>Import profile<input type="file" accept=".json" onchange="loadProfile(this)"></label><p id="profileStatus" role="status"></p></details></section>'+
 '<section class="panel pad"><h2>Planning brief</h2><p id="brief" class="muted">'+esc(planningBrief(planPrefs))+'</p><details><summary>Background planning method</summary><pre>'+esc(planningSkill)+'</pre></details>'+btn('Continue →','goStep(2)','green')+'</section></div></div>'
}
function applyProfile(id){
 if(!id)return
 const i=Number(id.slice(1))
 Object.assign(planPrefs,id==='defaults'?defaults:id[0]==='p'?profiles[i].prefs:{...defaults,...templates[i][1]})
 draw()
}
function saveProfile(download){
 const name=$('profileName').value.trim()
 if(!name){$('profileStatus').textContent='Enter a profile name.';return}
 if(missingStrategy(planPrefs)){$('strategy').focus();return}
 const entry={name,prefs:cleanPrefs(planPrefs)}
 if(download){
  const link=document.createElement('a')
  link.href=URL.createObjectURL(new Blob([pretty({version:1,...entry})],{type:'application/json'}))
  link.download='DirectoryDoctor-profile.json';link.click();setTimeout(()=>URL.revokeObjectURL(link.href),1000);return
 }
 const i=profiles.findIndex(p=>p.name===name)
 if(i>=0&&!window.confirm('Replace this saved profile?'))return
 profiles[i<0?profiles.length:i]=entry
 const ok=saveLocal('profiles',profiles)
 draw();$('profileStatus').closest('details').open=true;$('profileStatus').textContent=ok?'Profile saved locally.':'Available for this session only.'
}
async function loadProfile(input){
 const file=input.files[0];if(!file)return
 try{
  if(file.size>65536)throw Error()
  const p=JSON.parse(await file.text())
  if(p.version!==1||typeof p.name!=='string'||!p.prefs||typeof p.prefs.intensity!=='string')throw Error()
  if(!input.isConnected)return
  Object.assign(planPrefs,cleanPrefs(p.prefs));draw();$('profileName').value=p.name.slice(0,80)
  $('profileStatus').closest('details').open=true;$('profileStatus').textContent='Applied to this draft. Review privacy options before generating.'
 }catch{if(input.isConnected)$('profileStatus').textContent='Choose a valid DirectoryDoctor profile.'}
}
function estimate(){
 try{
  const {rows,goal}=buildPacket()
  const compact=JSON.stringify(rows).length>120*1024
  const body=compact?rows.map(n=>[n.id,n.parentId||'',n.kind,n.name]):rows
  const tokens=Math.ceil((JSON.stringify(body).length+goal.length+planningSkill.length+guide.length+JSON.stringify(planningSchema).length+JSON.stringify(packageExample()).length)/4)
  const price=llm.provider==='openai'?new Map([['gpt-6-luna',0.1],['gpt-6.2-sol',2],['gpt-6.3-astra',8]]).get(llm.model):null
  return '<p class="muted">'+rows.length.toLocaleString()+' visible entries · ~'+tokens.toLocaleString()+' input tokens'+(price?' · ~US$'+(price*tokens*(tokens>272000?2:1)/1e6).toFixed(3)+' input only':'')+'. Rough estimate. Output and reasoning cost extra.</p>'
 }catch(e){return '<p class="warn">'+esc(e.message)+'</p>'}
}
function generateStep(){
 const paths=[['ai','Connected AI','Generate in DirectoryDoctor'],['external','External assistant','Copy or download a package'],['import','Import JSON','Use an existing plan']]
 const cards=paths.map(([id,title,sub])=>'<button aria-pressed="'+(method===id)+'" onclick="chooseMethod(\''+id+'\')"><b>'+title+'</b><small>'+sub+'</small></button>').join('')
 let content
 if(method==='ai'){
  content='<section class="panel pad"><h2>Generate with AI</h2>'+(workspace.native?estimate()+llmAsk()+btn(llm.hasKey?'Change model':'Configure provider','page=3;draw()','plain'):'<p>Connected AI is available in the desktop app. Use the external assistant or import a sample plan here.</p>')+'</section>'
 }else if(method==='external'){
  content='<div class="exchange"><section class="panel pad package"><h2>Export planning package</h2><p>Give the package to ChatGPT, Claude or another assistant. Return here with the final JSON plan.</p>'+
   field('format','Export format')+field('mode','External conversation')+'<p id="summary"></p><details><summary>Preview package</summary><pre id="treeJson"></pre></details><div class="flex wrap">'+btn('Copy prompt','copyPackage()','green')+btn('Export package','savePackage()')+'</div><p role="status" id="packageStatus"></p><details><summary>Reference files</summary>'+btn('Download schema','download(1)')+btn('Example plan','download(2)')+(data.some(d=>d.note)?btn('Download requested changes','downloadNotes()'):'')+'</details></section>'+importPanel()+'</div>'
 }else content='<div class="exchange">'+importPanel()+'</div>'
 const hint=method!=='import'&&missingStrategy(planPrefs)?'<div class="warn">Custom needs a strategy. '+btn('Edit preferences','goStep(1)')+'</div>':''
 return '<div class="methods">'+cards+'</div>'+hint+content
}
function validateStep(){
 const items=proposal?.items||candidate||[]
 const totals=new Map()
 for(const item of items)totals.set(item.type,(totals.get(item.type)||0)+1)
 return '<section class="panel pad"><h2>'+(repair?'Resolve plan conflicts':'Validated proposal')+'</h2>'+
 metrics([...totals].map(([k,v])=>[v,k]))+
 (items.length?'<p>Snapshot and plan syntax checked. All changes start pending. Resolve any remaining merge conflicts in Review.</p>':'')+
 '<div id="generationStatus" role="status"></div><div id="result"></div><hr>'+btn('Back to generation','goStep(2)','plain')+(workspace.native&&llm.hasKey?btn('Regenerate with AI',"chooseMethod('ai')"):'')+'</section>'
}

const general=readLocal('general',{})
const preferences={
 start:general?.start==='Review'?'Review':'Plan',
 compact:general?.compact===true,
 history:general?.history!==false
}
if(preferences.start==='Review')page=0
document.body.classList.toggle('compact',preferences.compact)
function generalPanel(){
 return '<section class="panel pad"><h2>General</h2><label>Start on<select id="startPage"><option>Plan</option><option'+(preferences.start==='Review'?' selected':'')+'>Review</option></select></label>'+
 '<label class="tick"><input type="checkbox" id="compact"'+(preferences.compact?' checked':'')+'>Compact planning layout</label>'+
 '<label class="tick"><input type="checkbox" id="remember"'+(preferences.history?' checked':'')+'>Show recent directories</label>'+
 '<p class="muted">Turning this off clears the recent list. The desktop app retains the last folder for Rescan.</p>'+
 btn('Save general settings','saveGeneral()')+'<p id="generalSaved" role="status"></p></section>'
}
function saveGeneral(){
 preferences.start=$('startPage').value
 preferences.compact=$('compact').checked
 preferences.history=$('remember').checked
 if(!preferences.history){recent=[];saveLocal('recent',[])}
 document.body.classList.toggle('compact',preferences.compact)
 $('generalSaved').textContent=saveLocal('general',preferences)?'Saved on this device.':'Available for this session only.'
}
