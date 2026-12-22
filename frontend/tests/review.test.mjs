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

test('schema matches repository and import cannot authorise a change',()=>{
  const {run,click}=launch()
  const schema=JSON.parse(readFileSync(new URL('../../docs/plan.schema.json',import.meta.url)))
  assert.deepEqual(JSON.parse(run('JSON.stringify(schema)')),schema)
  click('Settings')
  click('Try example')
  click('Replace review with imported plan')
  assert.equal(run('data.length'),4)
  assert.throws(()=>run('parsePlan(JSON.stringify({...example,snapshotId:"wrong"}))'))
  assert.equal(run('example.operations[0].decision="approved";parsePlan(JSON.stringify(example))[0].status'),'Pending')
})
