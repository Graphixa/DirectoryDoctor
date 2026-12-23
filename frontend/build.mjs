// Keep the classic script order and relative assets used in the approved site.
import { copyFileSync, mkdirSync, rmSync } from 'node:fs'
const out = new URL('./dist/', import.meta.url)
rmSync(out, {recursive:true, force:true})
mkdirSync(out)
for (const file of ['index.html','app.js','schema.js','exchange.js','diff.js','diff.css','desktop.js','planning.js','wizard.js','duplicates.js','wizard.css']) {
  copyFileSync(new URL('./ui/'+file, import.meta.url), new URL(file, out))
}
