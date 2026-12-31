import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { JSDOM } from 'jsdom'

function launch() {
  const read = file => readFileSync(new URL('../ui/'+file, import.meta.url), 'utf8')
  const html = read('index.html').replace(/<script src="([^"]+)"><\/script>/g,
    (_, src) => '<script>'+read(src)+'</script>')
  const {window} = new JSDOM(html, {
    runScripts:'dangerously',
    beforeParse(w) {
      w.TextEncoder=TextEncoder;w.Blob=Blob
      w.HTMLElement.prototype.scrollIntoView = w.scrollBy = () => {}
      w.HTMLDialogElement.prototype.close = function(){ this.open=false }
      w.HTMLDialogElement.prototype.showModal = function(){ this.open=true }
    }
  })
  const {document} = window
  const click = label => {
    const button = [...document.querySelectorAll('button')].find(b=>b.textContent.trim()===label)
    assert.ok(button, label)
    button.click()
  }
  return {document,click,run:code=>window.eval(code)}
}

test('native trees skip demo Checklists and Diff pairs by operation not basename',()=>{
  const {document,run}=launch()
  run(`
    workspace.native=true
    nodes.splice(0,nodes.length,
      {id:'hr',kind:'folder',path:'HR',name:'HR'},
      {id:'g',kind:'folder',path:'HR/Guides',name:'Guides'},
      {id:'f',kind:'folder',path:'HR/Forms',name:'Forms'},
      {id:'ga',kind:'file',path:'HR/Guides/Admin.docx',name:'Admin.docx'},
      {id:'fa',kind:'file',path:'HR/Forms/Admin.docx',name:'Admin.docx'},
      {id:'src',kind:'folder',path:'Docs/Checklists',name:'Checklists'},
      {id:'dst',kind:'folder',path:'Docs/Forms/Checklists',name:'Checklists'}
    )
    byPath.clear();nodes.forEach(n=>byPath.set(n.path,n))
    proposed.splice(0,proposed.length,...nodes)
    data=[
      {type:'Move',from:'HR/Guides',to:'HR/Pool/Guides',files:['Admin.docx'],block:false,i:0,id:'op-guides',status:'Pending',note:'',targetIds:['g']},
      {type:'Move',from:'HR/Forms',to:'HR/Pool/Forms',files:['Admin.docx'],block:false,i:1,id:'op-forms',status:'Pending',note:'',targetIds:['f']},
      {type:'Merge',from:'Docs/Checklists',to:'Docs/Forms/Checklists',files:['A.docx'],block:true,i:2,id:'op-merge',status:'Pending',note:'',targetIds:['src'],choices:{}}
    ]
    rebuildCurrentFolders()
    after=false;diffMode=false;page=1;draw()
  `)
  const app=document.getElementById('app').textContent
  assert.equal(app.includes('Document Library'),false)
  assert.ok(app.includes('Checklists'))
  run('diffMode=true;draw()')
  const admins=[...document.querySelectorAll('.aligned')].filter(r=>r.textContent.includes('Admin.docx'))
  assert.equal(admins.length,2)
})

test('native Diff keeps a moved file with its current parent, not the destination folder',()=>{
  const {document,run}=launch()
  run(`
    workspace.native=true
    nodes.splice(0,nodes.length,
      {id:'hr',kind:'folder',path:'HR Drive',name:'HR Drive'},
      {id:'pol',kind:'folder',path:'HR Drive/Policies',name:'Policies',parentId:'hr'},
      {id:'lnk',kind:'file',path:'HR Drive/1-06.lnk',name:'1-06.lnk',parentId:'hr'}
    )
    byPath.clear();nodes.forEach(n=>byPath.set(n.path,n))
    data=[{type:'Move',from:'HR Drive/1-06.lnk',to:'HR Drive/Policies/1-06.lnk',files:[],block:false,i:0,id:'op-01',status:'Pending',note:'',targetIds:['lnk']}]
    rebuildCurrentFolders()
    diffPrefs.focus=true
    diffMode=true
    page=1
    draw()
  `)
  const rows=[...document.querySelectorAll('.aligned')]
  const current=row=>row.children[0].classList.contains('gapCell')?'':row.children[0].textContent
  const source=rows.findIndex(r=>current(r).includes('1-06.lnk'))
  const policies=rows.findIndex(r=>current(r).includes('Policies'))
  assert.ok(source>=0&&policies>=0&&source<policies)
  const kids=rows[policies].nextElementSibling
  assert.equal([...kids.querySelectorAll('.aligned')].some(r=>current(r).includes('1-06.lnk')),false)
})

test('aligned rows keep new parents, dual actions and inherited file labels distinct',()=>{
  const {document,click} = launch()
  click('Folder tree')
  click('Diff')
  const rows = [...document.querySelectorAll('.aligned')]
  const row = name => rows.find(r=>r.textContent.includes(name))
  assert.equal(row('People').querySelector('.New').textContent,'New')
  assert.deepEqual([...row('Letter Templates').querySelectorAll('.badge')].map(b=>b.textContent),
    ['Move','Rename','Move','Rename'])
  assert.deepEqual([...row('Admin.docx').querySelectorAll('.nodeName')].map(n=>n.textContent),
    ['Admin.docx','Admin.docx'])
  row('Interview Guides').querySelector('.fold').click()
  assert.ok(row('Interview Guides').nextElementSibling.hidden)
})

test('editing an approved destination revokes approval',()=>{
  const {document,click,run}=launch()
  click('Review')
  click('Approve & next')
  run('jump(0)')
  const input=document.querySelector('#dest')
  input.focus()
  input.value=input.value.replace(/Letters$/, 'Correspondence')
  input.blur()
  assert.equal(run('data[0].status'),'Pending')
  assert.match(run('data[0].to'),/Correspondence$/)
})

test('merge waits for a choice and preserves both files',()=>{
  const {run,click}=launch()
  run('jump(5)')
  click('Merge folders')
  assert.ok(run('data[5].block'))
  click('Keep both')
  assert.ok(!run('data[5].block'))
  assert.ok(run('mergePlan(data[5]).result.includes("Onboarding (2).docx")'))
})

test('skip omits incoming from dest and does not retain it as leave',()=>{
  const {run,click}=launch()
  run(`
    workspace.native=true
    snapshotId=''
    nodes.splice(0,nodes.length,
      {id:'src',kind:'folder',path:'In/A',name:'A'},
      {id:'dst',kind:'folder',path:'Out/A',name:'A'},
      {id:'sf',kind:'file',path:'In/A/x.txt',name:'x.txt'},
      {id:'df',kind:'file',path:'Out/A/x.txt',name:'x.txt'},
      {id:'se',kind:'file',path:'In/A/y.txt',name:'y.txt'},
      {id:'nested',kind:'file',path:'In/A/Sub/z.txt',name:'z.txt'},
      {id:'had',kind:'file',path:'Out/A/Sub/z.txt',name:'z.txt'}
    )
    data=[{type:'Move',from:'In/A',to:'Out/A',files:['x.txt','y.txt','Sub/z.txt'],block:true,i:0,id:'op',status:'Pending',note:'',why:'',targetIds:['src'],choices:{}}]
    idx=0;page=0;draw()
  `)
  click('Merge folders')
  assert.ok(run('data[0].block'))
  click('Skip')
  const p=JSON.parse(run('JSON.stringify(mergePlan(data[0]))'))
  assert.equal(p.skipped.includes('x.txt'),true)
  assert.equal(p.left.includes('x.txt'),false)
  assert.equal(p.result.includes('x.txt'),true)
  assert.equal(p.renamed.some(n=>n.toLowerCase().startsWith('x (')),false)
  assert.equal(p.result.includes('y.txt'),true)
  assert.ok(run('data[0].block'))
  run(`
    const nested=[...document.querySelectorAll('.warn')].find(w=>w.textContent.includes('Sub/z.txt'))
    ;[...nested.querySelectorAll('button')].find(b=>b.textContent.includes('Leave incoming in source')).click()
  `)
  assert.ok(!run('data[0].block'))
  assert.ok(run('mergePlan(data[0]).left.includes("Sub/z.txt")'))
  assert.ok(!run('mergePlan(data[0]).skipped.includes("Sub/z.txt")'))
  assert.equal(run('data[0].choices["x.txt"]'),'skip')
  assert.equal(run('data[0].choices["Sub/z.txt"]'),'leave')
})

test('browser demo still boots without a desktop bridge',()=>{
  const {run}=launch()
  assert.equal(run('workspace.native'),false)
  assert.equal(run('data.length'),12)
  assert.equal(run('relativeFromDisplay("D:\\\\Work\\\\HR\\\\Letters","D:\\\\Work","D:\\\\Work\\\\HR","HR")'),'HR/Letters')
  assert.equal(run('relativeFromDisplay("C:\\\\Nope","D:\\\\Work","D:\\\\Work\\\\HR","HR")'),null)
})

test('native display paths cover more than one scanned directory',()=>{
  const {run}=launch()
  run(`
    workspace.native=true
    workspace.root='C:\\\\Users\\\\Josh\\\\Downloads'
    workspace.roots=[
      {name:'Downloads',path:'C:\\\\Users\\\\Josh\\\\Downloads'},
      {name:'Documents',path:'C:\\\\Users\\\\Josh\\\\Documents'}
    ]
  `)
  assert.equal(run('winNative("Downloads/photo.jpg")'),'C:\\Users\\Josh\\Downloads\\photo.jpg')
  assert.equal(run('winNative("Documents/notes.txt")'),'C:\\Users\\Josh\\Documents\\notes.txt')
  assert.equal(run('relativeFromScan("C:\\\\Users\\\\Josh\\\\Documents\\\\Inbox\\\\a.txt")'),'Documents/Inbox/a.txt')
  assert.equal(run('relativeFromScan("D:\\\\Other\\\\a.txt")'),null)
})

test('native review labels more than one scanned directory',()=>{
  const {document,run}=launch()
  run(`
    workspace.native=true
    workspace.root='C:\\\\Users\\\\Josh\\\\Downloads'
    workspace.roots=[
      {name:'Downloads',path:'C:\\\\Users\\\\Josh\\\\Downloads'},
      {name:'Documents',path:'C:\\\\Users\\\\Josh\\\\Documents'},
      {name:'Desktop',path:'C:\\\\Users\\\\Josh\\\\Desktop'}
    ]
    data=[{type:'Rename',from:'Downloads/a.txt',to:'Downloads/b.txt',files:[],block:false,i:0,id:'op1',status:'Pending',note:'',why:''}]
    imported=true
    page=0
    draw()
  `)
  assert.match(document.querySelector('#app small').textContent,/3 folders/)
})

test('schema matches repository and import cannot authorise a change',()=>{
  const {run,click}=launch()
  const schema=JSON.parse(readFileSync(new URL('../../docs/plan.schema.json',import.meta.url)))
  assert.deepEqual(JSON.parse(run('JSON.stringify(schema)')),schema)
  click('Continue →');click('Continue →')
  click('Try example')
  click('Replace review with imported plan')
  assert.equal(run('data.length'),4)
  assert.throws(()=>run('parsePlan(JSON.stringify({...example,snapshotId:"wrong"}))'))
  assert.equal(run('example.operations[0].decision="approved";parsePlan(JSON.stringify(example))[0].status'),'Pending')
})

test('native review plan offers dry run not live execute',()=>{
  const {document,run}=launch()
  run(`
    workspace.native=true
    data=[{type:'Rename',from:'HR/a.txt',to:'HR/b.txt',files:[],block:false,i:0,id:'op1',status:'Approved',note:'',why:''}]
    done=false
    summaryPlan()
  `)
  const t=document.getElementById('modal').textContent
  assert.ok(t.includes('Dry run'))
  assert.equal(t.includes('Simulate approved changes'),false)
  assert.equal(t.includes('Execute'),false)
})

test('browser demo still simulates approved changes',()=>{
  const {document,run}=launch()
  run(`
    workspace.native=false
    data.forEach(d=>{d.status='Approved';d.block=false})
    done=false
    summaryPlan()
  `)
  const t=document.getElementById('modal').textContent
  assert.ok(t.includes('Simulate approved changes'))
  assert.equal(t.includes('Dry run'),false)
})

test('demo activity empty state and settings categories',()=>{
  const {document,click}=launch()
  click('Activity')
  const activity=document.getElementById('app').textContent
  assert.ok(activity.includes('Review a change to see your decisions here.'))
  assert.ok(activity.includes('Download JSON'))
  click('Settings')
  const settings=document.getElementById('app').textContent
  assert.ok(settings.includes('File operations'))
  assert.ok(settings.includes('Safety'))
  assert.ok(settings.includes('About'))
  assert.ok(settings.includes('Planning defaults'))
  assert.ok(!settings.includes('Import change plan'))
  assert.equal(settings.includes('Appearance'),false)
})

test('native activity labels dry-run journal rows as not recoverable',()=>{
  const {document,run}=launch()
  run(`
    workspace.native=true
    activity={dryRun:true,recoverable:false,recovery:'No files were changed. Dry-run steps cannot be rolled back because nothing moved.',events:[{kind:'journal',at:'2026-01-01T00:00:00Z',action:'rename',from:'HR/a.txt',to:'HR/b.txt',status:'ok',dryRun:true,recoverable:false},{kind:'decision',status:'Approved',decision:'approved',from:'HR/a.txt',to:'HR/b.txt'}]}
    page=2;draw()
  `)
  const t=document.getElementById('app').textContent
  assert.ok(t.includes('Dry-run'))
  assert.ok(t.includes('HR/a.txt'))
  assert.ok(t.includes('HR/b.txt'))
  assert.ok(t.includes('Not recoverable'))
  assert.ok(t.includes('cannot be rolled back'))
  assert.equal(t.includes('completed move'),false)
})

test('LLM instructions stay in sync with the export guide',()=>{
  const md=readFileSync(new URL('../../docs/LLM_INSTRUCTIONS.md',import.meta.url),'utf8')
  const {run}=launch()
  assert.ok(md.includes(run('guide')))
})

test('demo settings do not collect an LLM key',()=>{
  const {document,click}=launch()
  click('Settings')
  assert.equal(document.querySelector('#llmKey'),null)
  assert.equal(document.querySelector('#llmProvider'),null)
  assert.equal(document.getElementById('app').textContent.includes('Key stored locally'),false)
})

test('native LLM settings need a key before listing models',()=>{
  const {document,run}=launch()
  run(`
    workspace.native=true
    llm.hasKey=false
    page=3;settings()
  `)
  assert.ok(document.querySelector('#llmProvider'))
  assert.ok(document.querySelector('#llmKey'))
  const model=document.querySelector('#llmModel')
  assert.ok(model)
  assert.equal(model.disabled,true)
  assert.ok(document.getElementById('app').textContent.includes('Save a key first'))
  assert.ok([...document.querySelectorAll('#llmProvider option')].some(o=>o.value==='openrouter'))
})

test('native LLM settings mask a stored key until Change', async ()=>{
  const {document,click,run}=launch()
  run(`
    workspace.native=true
    llm.hasKey=true
    window.fetch=async (url,opts)=>{
      if(String(url).includes('/api/settings/models')){
        return {ok:true,status:200,statusText:'OK',text:async()=>JSON.stringify({models:['gpt-4o-mini'],llmModel:'gpt-4o-mini'})}
      }
      if(String(url).includes('/api/settings')){
        const body=JSON.parse((opts&&opts.body)||'{}')
        window.__llmPosts=window.__llmPosts||[]
        window.__llmPosts.push(body)
        return {ok:true,status:200,statusText:'OK',text:async()=>JSON.stringify({hasKey:!body.clearKey,llmProvider:'openai',llmModel:'gpt-4o-mini'})}
      }
      throw new Error('unexpected '+url)
    }
    page=3;settings()
  `)
  const key=()=>document.querySelector('#llmKey')
  assert.equal(key().type,'password')
  assert.equal(key().disabled,true)
  assert.equal(key().readOnly,true)
  assert.equal(key().value,'••••••••••••••••')
  assert.ok(document.getElementById('app').textContent.includes('Change API key'))
  assert.equal(document.getElementById('app').textContent.includes('Key saved'),false)
  click('Change API key')
  assert.equal(key().disabled,false)
  assert.equal(key().value,'')
  assert.ok(key().placeholder.includes('Paste new key'))
  click('Cancel')
  assert.equal(key().disabled,true)
  assert.equal(key().value,'••••••••••••••••')
  await run('saveLLM()')
  assert.equal('llmAPIKey' in run('window.__llmPosts[0]'),false)
  click('Change API key')
  await run('saveLLM()')
  assert.equal('llmAPIKey' in run('window.__llmPosts[1]'),false)
  assert.equal(key().disabled,true)
  assert.equal(key().value,'••••••••••••••••')
  click('Change API key')
  await run("$('llmKey').value='sk-live-new';saveLLM()")
  assert.equal(run('window.__llmPosts[2].llmAPIKey'),'sk-live-new')
  assert.equal(key().disabled,true)
  assert.equal(key().value,'••••••••••••••••')
  assert.equal(document.getElementById('app').textContent.includes('sk-live-new'),false)
  await run('clearLLM()')
  assert.equal(run('window.__llmPosts[3].clearKey'),true)
  assert.equal(key().disabled,false)
  assert.equal(key().value,'')
  assert.equal(document.getElementById('app').textContent.includes('Change API key'),false)
})

test('native LLM settings list models after a key is saved', async ()=>{
  const {document,run}=launch()
  run(`
    workspace.native=true
    llm.hasKey=true
    window.fetch=async (url)=>{
      if(String(url).includes('/api/settings/models')){
        return {ok:true,status:200,statusText:'OK',text:async()=>JSON.stringify({models:['gpt-4o-mini','gpt-4o'],llmModel:'gpt-4o-mini'})}
      }
      throw new Error('unexpected '+url)
    }
    page=3;settings()
  `)
  await run('fillLLMModels()')
  const opts=[...document.querySelectorAll('#llmModel option')].map(o=>o.value)
  assert.ok(opts.includes('gpt-4o'))
  assert.ok(opts.includes('gpt-4o-mini'))
  assert.equal(document.querySelector('#llmModel').disabled,false)
  assert.ok(document.getElementById('llmModelsHint').textContent.includes('models available'))
})

test('native LLM generate stays pending and never shows a key', async ()=>{
  const {document,run}=launch()
  run(`
    workspace.native=true
    llm.hasKey=true
    snapshotId='scan-1'
    window.fetch=async (url)=>{
      if(String(url).includes('/api/settings/models')){
        return {ok:true,status:200,statusText:'OK',text:async()=>JSON.stringify({models:['gpt-4o-mini'],llmModel:'gpt-4o-mini'})}
      }
      if(String(url).includes('/api/plan/generate')){
        const body=JSON.stringify({ok:true,items:[{id:'op1',i:0,from:'HR/a.txt',to:'HR/b.txt',type:'Rename',status:'Pending',decision:'pending'}],plan:{schemaVersion:'0.1',id:'p',snapshotId:'scan-1',operations:[{id:'op1',revision:1,action:'rename',targetIds:['f'],newName:'b.txt',decision:'pending'}]}})
        return {ok:true,status:200,statusText:'OK',text:async()=>body}
      }
      throw new Error('unexpected '+url)
    }
    chooseMethod('ai')
  `)
  const app=document.getElementById('app').textContent
  assert.ok(app.includes('Connected AI'))
  assert.ok(app.includes('Generate plan'))
  assert.ok(app.includes('stay pending'))
  assert.equal(app.includes('sk-live'),false)
  assert.equal(document.querySelector('#llmKey'),null)
  await run('generatePlan()')
  assert.equal(run('proposal.items[0].status'),'Pending')
  assert.equal(run('proposal.items[0].decision'),'pending')
  assert.ok(document.getElementById('generationStatus').textContent.includes('pending'))
})

test('AI package formats share a filtered tree and versioned schema',()=>{
 const {run,click,document}=launch()
 click('Continue →');click('Continue →')
 assert.equal(document.querySelector('#format').value,'md')
 assert.match(document.querySelector('#treeJson').textContent,/DirectoryDoctor AI planning package/)
 assert.deepEqual(JSON.parse(run('JSON.stringify(planningSchema)')),JSON.parse(readFileSync(new URL('../../docs/plan.v0.2.schema.json',import.meta.url))))
 for(const format of ['md','json','zip']){
   const text=run("planPrefs.format='"+format+"'; planPrefs.files='Masked names';planPrefs.exclude='Management/HR/Interview Guides';buildPacket().text")
   assert.ok(text.includes('snapshotId'))
   assert.doesNotMatch(text,/Welcome Letter.docx|Interview Guides|Admin.docx/)
 }
 assert.equal(run("planPrefs.files='Folders only';buildPacket().files"),0)
 assert.throws(()=>run("planPrefs.exclude='NoSuchFolder';buildPacket()"))
})
test('new parent plus dependent move works in browser and invalid dependency fails',()=>{
 const {run}=launch()
 run(`
  const trial=JSON.parse(buildPacket().parts['example.plan.json'])
  trial.snapshotId=snapshotId
  trial.operations[0].destinationParentId=byPath.get('Management/HR').id
  trial.operations[0].newName='New category'
  trial.operations[1].targetIds=[byPath.get('Management/HR/Letter Templates').id]
  window.trial=trial
 `)
 assert.equal(run('parsePlan(JSON.stringify(window.trial))[1].to'),'Management/HR/New category/Letter Templates')
 run('candidate=parsePlan(JSON.stringify(window.trial));openPlan()')
 assert.equal(run('data[0].type'),'New')
 assert.throws(()=>run('trial.operations[1].dependsOn=["missing"];parsePlan(JSON.stringify(trial))'))
})

test('ZIP footer links to the package directory',async()=>{
 const {run}=launch()
 const bytes=Buffer.from(await run("zipPackage(buildPacket().parts).arrayBuffer()"))
 assert.equal(bytes.readUInt32LE(bytes.length-22),0x06054b50)
 assert.equal(bytes.readUInt32LE(bytes.readUInt32LE(bytes.length-6)),0x02014b50)
})

test('one click sends the shared brief and opens pending review after a settings redraw',async()=>{
 const {run,document,click}=launch()
 run(`
  workspace.native=true;llm.hasKey=true;page=4;data=[]
  window.calls=[]
  window.fetch=async(url,opts)=>{
   if(url==='/api/plan/generate'){
    calls.push(JSON.parse(opts.body))
    await new Promise(resolve=>window.finish=resolve)
    return {ok:true,text:async()=>JSON.stringify({items:[{id:'a',from:'HR/a',to:'HR/b',type:'Rename',decision:'approved',status:'Approved'}]})}
   }
   return {ok:true,text:async()=>'{}'}
  }
  chooseMethod('ai')
 `)
 click('Generate plan')
 assert.equal(document.querySelector('#generate').disabled,true)
 run('page=3;draw();page=4;draw();generatePlan()')
 assert.equal(run('calls.length'),1)
 assert.equal(run('calls[0].goal'),run('buildPacket().goal'))
 assert.match(run('calls[0].goal'),/Organise the scanned directory/)
 assert.ok(readFileSync(new URL('../../internal/app/llm.go',import.meta.url),'utf8').includes(run('strategies.Conservative')))
 run('finish()')
 await new Promise(resolve=>setTimeout(resolve,0))
 assert.equal(run('step'),3)
 click('Review AI plan')
 assert.equal(run('page'),0)
 assert.equal(run('data[0].decision'),'pending')
})

test('extra context and provider failure stay beside the action',async()=>{
 const {run,document}=launch()
 run(`
  workspace.native=true;llm.hasKey=true;chooseMethod('ai')
  planPrefs.goal='Organise Management'
  window.fetch=async(url,opts)=>{
   window.sent=JSON.parse(opts.body)
   return {ok:false,text:async()=>'{"error":{"message":"Provider rate limited"}}'}
  }
 `)
 await run('generatePlan()')
 assert.match(run('sent.goal'),/Extra context: Organise Management/)
 assert.match(document.querySelector('#generationStatus').textContent,/Provider rate limited/)
 assert.equal(document.querySelector('#generate').disabled,false)
})

test('resolve duplicate AI targets locally without losing other selected files',async()=>{
 const {run,document}=launch()
 run(`
  workspace.native=true;llm.hasKey=true;chooseMethod('ai')
  window.requests=[]
  window.fetch=async(url,opts)=>{
   requests.push(url)
   if(url==='/api/plan/generate')return {ok:false,text:async()=>JSON.stringify({
    findings:[{code:'conflicting_operation',message:'duplicate'}],
    repairPlan:{snapshotId,operations:[
     {id:'op-05',action:'move_selection',targetIds:['x','y'],destinationParentId:'dest'},
     {id:'op-09',action:'rename',targetIds:['x'],newName:'New name'}
    ]}
   })}
   window.check=JSON.parse(opts.body)
   return {ok:true,text:async()=>JSON.stringify({items:[{id:'op-05'},{id:'op-09'}]})}
  }
 `)
 await run('generatePlan()')
 assert.match(document.querySelector('#resolve0').textContent,/op-09/)
 await run('resolveTargets()')
 assert.equal(run('requests.length'),1)
 document.querySelector('#resolve0').value='1'
 await run('resolveTargets()')
 assert.equal(run('requests.join(",")'),'/api/plan/generate,/api/plan')
 assert.equal(run('check.preview'),true)
 assert.equal(run('check.plan.operations[0].targetIds.join()'),'y')
 assert.equal(run('check.plan.operations[1].targetIds.join()'),'x')
 assert.equal(run('proposal.items[0].decision'),'pending')
})

test('Plan opens first and draft preferences, JSON and review survive navigation',()=>{
 const {document,run,click}=launch()
 assert.equal(document.querySelector('h1').textContent,'Plan')
 run("data[0].note='Retain';data[0].status='Approved'")
 click('Continue →')
 run("document.querySelector('#depth').value='5';setPref(document.querySelector('#depth'));planPrefs.goal='Preserve HR';planPrefs.intensity='Balanced'")
 click('Continue →')
 assert.match(run('buildPacket().goal'),/5 folder levels/)
 assert.match(run('buildPacket().goal'),/Preserve HR/)
 run("setDraft('draft text')")
 click('Settings');click('Folder tree');click('Review');click('Plan')
 assert.equal(document.querySelector('#json').value,'draft text')
 click('Try example')
 click('Settings');click('Return to Plan')
 assert.equal(run('step'),3)
 assert.equal(run('data[0].note'),'Retain')
 assert.equal(run('data[0].status'),'Approved')
 assert.equal(run('candidate.length'),4)
})

test('portable profiles accept known planning fields only',()=>{
 const {run}=launch()
 const safe=JSON.parse(run('JSON.stringify(cleanPrefs({intensity:"Balanced",depth:"99",files:"Folders only",apiKey:"secret",hidden:"yes"}))'))
 assert.equal(safe.intensity,'Balanced')
 assert.equal(safe.depth,'3')
 assert.equal(safe.hidden,false)
 assert.equal(safe.files,'Folders only')
 assert.equal('apiKey' in safe,false)
})

test('Quick plan starts one request and preserves an existing review until replaced',async()=>{
 const {run,click}=launch()
 run(`
  workspace.native=true; llm.hasKey=true; workspace.root='HR'
  data[0].note='Unsaved note'
  window.sent=0
  window.fetch=async(url,opts)=>{
   sent++
   return {ok:true,text:async()=>JSON.stringify({items:[{id:'op',from:'HR/a',to:'HR/b',type:'Rename'}]})}
  }
  draw()
 `)
 click('Quick plan')
 await new Promise(resolve=>setTimeout(resolve,0))
 assert.equal(run('step'),3)
 assert.equal(run('sent'),1)
 assert.equal(run('data[0].note'),'Unsaved note')
 assert.equal(run('proposal.items[0].decision'),'pending')
})

test('failed rescan retains the review and draft',async()=>{
 const {run}=launch()
 run(`
  workspace.native=true;data[0].note='Retain';draft='Keep'
  window.fetch=async()=>({ok:true,text:async()=>JSON.stringify({snapshotId,scan:{running:false,error:'Unavailable'}})})
 `)
 await run('pollScan()')
 assert.equal(run('data[0].note'),'Retain')
 assert.equal(run('draft'),'Keep')
})

test('planning strategy, context and controls update the exact exported brief',()=>{
 const {document,run,click}=launch()
 click('Continue →')
 const change=(id,value)=>{
  const el=document.getElementById(id)
  if(el.type==='checkbox')el.checked=value
  else el.value=value
  el.dispatchEvent(new document.defaultView.Event(el.tagName==='TEXTAREA'?'input':'change'))
 }
 const brief=()=>document.getElementById('brief').textContent
 assert.match(brief(),/obvious misfiling/)
 change('intensity','Balanced')
 assert.match(brief(),/Compare related branches/)
 change('intensity','Comprehensive')
 assert.match(brief(),/whole visible tree/)
 change('intensity','Custom')
 assert.equal(document.getElementById('strategyField').hidden,false)
 assert.throws(()=>run('buildPacket()'),/custom instructions/)
 change('strategy','Only organise loose invoices.')
 change('depth','4');change('merges',false);change('goal','Protect Payroll')
 assert.match(brief(),/4 folder levels/)
 assert.match(brief(),/Do not propose — folder merges/)
 assert.match(brief(),/Protect Payroll/)
 assert.match(brief(),/Only organise loose invoices/)
 assert.equal(brief(),run('buildPacket().goal'))
 change('intensity','Conservative')
 assert.doesNotMatch(brief(),/invoices/)
 change('intensity','Custom')
 assert.match(brief(),/invoices/)
 const skill=readFileSync(new URL('../../docs/PLANNING_SKILL.md',import.meta.url),'utf8')
 assert.equal(run('planningSkill'),skill.replaceAll('\r\n','\n'))
 for(const format of ['md','json','zip']){
  const text=run("planPrefs.format='"+format+"';buildPacket().text")
  assert.ok(text.includes('Only organise loose invoices'))
  assert.ok(text.includes('DirectoryDoctor planning method'))
 }
})

test('blank custom strategy stops a paid call while preserving manual import',async()=>{
 const {run,click}=launch()
 run("workspace.native=true;llm.hasKey=true;window.calls=0;window.fetch=async()=>{calls++};planPrefs.intensity='Custom';chooseMethod('ai')")
 await run('generatePlan()')
 assert.equal(run('calls'),0)
 run("chooseMethod('import')")
 assert.ok(run("!!document.getElementById('json')"))
})

test('local comparison distinguishes older copies and preserves merge decisions',async()=>{
 const {run,document}=launch()
 run(`
 workspace.native=true;step=0;page=4
 nodes.splice(0,nodes.length,
 {id:'r',kind:'folder',path:'HR'},
 {id:'s',parentId:'r',kind:'folder',path:'HR/Old'},
 {id:'t',parentId:'r',kind:'folder',path:'HR/New'},
 {id:'a',parentId:'s',kind:'file',path:'HR/Old/Checklist.docx',size:20},
 {id:'b',parentId:'t',kind:'file',path:'HR/New/Checklist.docx',size:20},
 {id:'h',parentId:'t',kind:'file',path:'HR/New/.hidden',size:20})
 data=[{i:0,from:'HR/Old',to:'HR/New',type:'Merge',files:['Checklist.docx'],block:true,why:'Test',status:'Pending',choices:{}}]
 window.fetch=async(url,opts)=>{
  window.called=[url,JSON.parse(opts.body)]
  return {ok:true,text:async()=>JSON.stringify({pairs:[{a:'b',b:'a',older:'a'}],checked:2,skipped:0})}
 }
 draw()
 `)
 await run('compareFiles()')
 assert.equal(run('called[0]'),'/api/duplicates')
 assert.equal(run("called[1].scope.join()"),'a,b')
 assert.match(document.querySelector('.duplicate').textContent,/Recycle Bin preview · HR\/Old/)
 run('jump(0)')
 assert.match(document.querySelector('#detail').textContent,/Byte-for-byte match/)
 assert.equal(run('data[0].block'),true)
 assert.equal(run('Object.keys(data[0].choices).length'),0)
 assert.doesNotMatch(run('buildPacket().text'),/Recycle Bin preview/)
 run("planPrefs.exclude='HR/Old'")
 await run('compareFiles(0)')
 assert.match(document.querySelector('#detail').textContent,/Both paths must be visible/)
})

test('Diff connects either endpoint only on click and badges jump to review',()=>{
 const {run,click,document}=launch()
 click('Folder tree');click('Diff')
 const row=[...document.querySelectorAll('.aligned')].find(r=>r.textContent.includes('Letter Templates'))
 const [left,right]=row.querySelectorAll('.nodeName')
 assert.equal(document.querySelector('.connector'),null)
 right.click()
 assert.equal(document.querySelectorAll('.connector').length,1)
 assert.match(document.querySelector('#pathPair').textContent,/People.*Letters/)
 left.click()
 assert.equal(document.querySelector('.pinned'),null)
 left.click()
 document.dispatchEvent(new document.defaultView.KeyboardEvent('keydown',{key:'Escape'}))
 assert.equal(document.querySelector('.connector'),null)
 right.click()
 row.querySelector('.badge').click()
 assert.equal(run('page'),0)
 assert.equal(run('idx'),0)
})

test('Diff overview reveals the operation and neutral descendants filter out',()=>{
 const {run,click,document}=launch()
 click('Folder tree');click('Diff')
 const initial=document.querySelectorAll('.aligned').length
 assert.ok(document.querySelector('.inherited'))
 assert.equal(document.querySelectorAll('.minimap button').length,run('data.length'))
 click('Collapse all')
 document.querySelector('.minimap button').click()
 assert.equal(document.querySelector('.pinned').closest('[hidden]'),null)
 click('↓ Next')
 assert.match(document.querySelector('#pathPair').textContent,/Employee Records/)
 click('↑ Previous')
 assert.match(document.querySelector('#pathPair').textContent,/Letter Templates/)
 document.querySelector('.compareTools input').click()
 assert.equal(document.querySelector('.inherited'),null)
 assert.ok(document.querySelectorAll('.aligned').length<initial)
})

test('Diff distinguishes proposed-only folders, pink merge and untouched native entries',()=>{
 const {run,click,document}=launch()
 run(`
 workspace.native=true
 nodes.splice(0,nodes.length,{id:'r',kind:'folder',path:'HR'},{id:'f',kind:'file',path:'HR/Keep.pdf'})
 byPath.clear();nodes.forEach(n=>byPath.set(n.path,n));rebuildCurrentFolders()
 data=[{type:'New',from:'HR/New',to:'HR/New',files:[],i:0,status:'Pending'},{type:'Merge',from:'HR/Source',to:'HR/Target',files:[],i:1,status:'Pending'}]
 `)
 click('Folder tree');click('Diff')
 assert.match(document.querySelector('#diffBox').textContent,/Keep.pdf/)
 const added=document.querySelector('[data-tone="New"].aligned')
 assert.ok(added.querySelector('.gapCell'))
 added.querySelector('.nodeName').click()
 assert.equal(added.querySelector('.connector'),null)
 assert.ok(document.querySelector('.aligned[data-tone="Merge"] .badge.Merge'))
})

test('aligned move includes empty folder leaves and shows inherited full paths',()=>{
 const {run,document,click}=launch()
 run(`
 workspace.native=true;workspace.root='D:/HR'
 nodes.splice(0,nodes.length,{kind:'folder',path:'HR'},{kind:'folder',path:'HR/Letters'},{kind:'folder',path:'HR/Letters/Empty'})
 byPath.clear();nodes.forEach(n=>byPath.set(n.path,n));rebuildCurrentFolders()
 data=[{type:'Move',from:'HR/Letters',to:'HR/People/Letters',files:[],i:0,status:'Pending'}]
 `)
 click('Folder tree');click('Diff')
 const inherited=document.querySelectorAll('.inherited .nodeName')
 assert.deepEqual([...inherited].map(n=>n.textContent),['Empty','Empty'])
 inherited[0].click()
 assert.match(document.querySelector('#pathPair').textContent,/People.*Letters.*Empty/)
 assert.equal(document.querySelectorAll('.connector').length,1)
})

test('Diff keeps one Risk Management branch across different destinations',()=>{
 const {run,document,click}=launch()
 run(`
 workspace.native=true
 nodes.splice(0);byPath.clear()
 const risk='HR/Policies/4. Risk Management/'
 add(risk+'Register.xlsx','file');add(risk+'CH-03.pdf','file');add(risk+'Policy.pdf','file')
 add('HR/Checklists/Other.pdf','file')
 rebuildCurrentFolders()
 data=['Registers/Register.xlsx','Checklists/CH-03.pdf'].map((to,i)=>({
  i,type:'Move',from:risk+base(to),to:'HR/'+to,files:[],status:'Pending'
 }))
 `)
 click('Folder tree');click('Diff')
 for(const side of ['first','last']){
  const names=[...document.querySelectorAll('.aligned>.treeLine:'+side+'-child .nodeName')].map(el=>el.textContent)
  for(const name of ['Policies','4. Risk Management','Register.xlsx','CH-03.pdf','Policy.pdf'])
   assert.equal(names.filter(x=>x===name).length,1,name)
 }
 assert.equal(document.querySelector('.driveRow .subcount').textContent,'2 changes')
 assert.equal(document.querySelectorAll('.minimap button').length,2)
 const ends=[...document.querySelectorAll('.nodeName')].filter(el=>el.textContent==='CH-03.pdf')
 ends[1].click()
 assert.equal(document.querySelectorAll('.pinned').length,2)
 assert.equal(document.querySelectorAll('.connector').length,1)
 click('Show source');click('Show destination')
 ends[0].click()
 assert.equal(document.querySelector('.pinned'),null)
 document.querySelector('.compareTools input').click()
 click('Collapse all');click('↓ Next')
 assert.equal(document.querySelectorAll('.pinned').length,2)
 assert.equal(document.querySelector('[hidden] .pinned'),null)
})
