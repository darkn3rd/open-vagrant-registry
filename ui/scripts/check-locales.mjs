// Checks src/locales against the code:
//   - every key the code uses is in en.yaml
//   - every key in en.yaml is used
//   - other languages only have keys en.yaml has, with the same
//     {{placeholders}} and <tags>
// Run with `npm run lint`.
import { readdirSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { parse } from 'yaml'

const root = path.resolve(import.meta.dirname, '../src')
const dir = path.join(root, 'locales')
let errors = 0
const fail = (msg) => {
  errors++
  console.error(`  ${msg}`)
}

function flatten(tree, prefix = '', out = new Map()) {
  for (const [k, v] of Object.entries(tree ?? {})) {
    const key = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === 'object') flatten(v, key, out)
    else out.set(key, String(v))
  }
  return out
}
const load = (file) => flatten(parse(readFileSync(path.join(dir, file), 'utf8')))
const marks = (s) => [...s.matchAll(/\{\{\s*(\w+)\s*\}\}|<\/?(\w+)\s*\/?>/g)].map((m) => m[0].replace(/\s/g, '')).sort().join(' ')

const en = load('en.yaml')

// Keys in the code: t('a.b'), <Text k="a.b">, and t(`a.b.${x}`) which uses
// everything under a.b.
const used = new Set()
const prefixes = new Set()
for (const f of readdirSync(root, { recursive: true })) {
  if (!/\.tsx?$/.test(f)) continue
  const src = readFileSync(path.join(root, f), 'utf8')
  for (const m of src.matchAll(/\bt\(\s*'([^']+)'|\bk="([^"]+)"/g)) used.add(m[1] ?? m[2])
  for (const m of src.matchAll(/\bt\(\s*`([\w.]+)\.\$\{/g)) prefixes.add(`${m[1]}.`)
}

console.log('en.yaml')
for (const k of used) if (!en.has(k)) fail(`missing: ${k}`)
for (const p of prefixes) if (![...en.keys()].some((k) => k.startsWith(p))) fail(`missing: ${p}*`)
for (const k of en.keys()) {
  if (!used.has(k) && ![...prefixes].some((p) => k.startsWith(p))) fail(`unused: ${k}`)
}

for (const file of readdirSync(dir).filter((f) => f.endsWith('.yaml') && f !== 'en.yaml')) {
  console.log(file)
  for (const [k, v] of load(file)) {
    if (!en.has(k)) fail(`not in en.yaml: ${k}`)
    else if (marks(v) !== marks(en.get(k))) fail(`${k}: placeholders or tags differ from en.yaml`)
  }
}

if (errors) {
  console.error(`\n${errors} problem(s) in src/locales`)
  process.exit(1)
}
console.log('locales ok')
