import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { JSDOM } from 'jsdom'
import builder from './builder.js'
import globals from './globals.js'

const bundle = fs.readFileSync(
  new URL('../public/bard.js', import.meta.url),
  'utf8',
)

test('adding, editing and disabling a Bard set updates the submitted document', async (t) => {
  const { window } = new JSDOM(
    `<form><div class="bard" data-sets="{}" x-ignore>
    <textarea name="content">[{"type":"paragraph","content":[{"type":"text","text":"Intro"}]}]</textarea>
  </div></form>`,
    {
      runScripts: 'outside-only',
      pretendToBeVisual: true,
      url: 'https://test.local',
    },
  )
  t.after(() => window.close())
  window.eval(bundle)
  const doc = window.document
  const select = doc.querySelector('.bard-bar select')
  select.value = 'quote'
  select.dispatchEvent(new window.Event('change'))
  const field = doc.querySelector('.set-card textarea')
  field.value = 'Quoted text'
  field.dispatchEvent(new window.Event('input', { bubbles: true }))
  const data = () =>
    JSON.parse(new window.FormData(doc.querySelector('form')).get('content'))
  const set = () => data().find((node) => node.type === 'set')
  assert.equal(set().attrs.values.quote, 'Quoted text')
  doc.querySelector('button[title="Toggle visibility"]').click()
  assert.equal(set().attrs.enabled, false)
  assert.equal(set().attrs.values.quote, 'Quoted text')
  doc.querySelector('button[title="Remove set"]').click()
  assert.equal(set(), undefined)
  assert.equal(data()[0].content[0].text, 'Intro')
})

test('blueprint editing preserves custom field metadata and leaves the original alone', () => {
  const original = {
    Kind: 'Blueprint',
    Data: {
      fields: [{ handle: 'title', field: { type: 'text', custom: true } }],
    },
  }
  const form = builder()
  form.open(original)
  const group = form.sections[0]
  form.add(group, false)
  form.move(group.fields, 1, -1)
  assert.equal(group.fields[1].field.custom, true)
  assert.equal(original.Data.fields.length, 1)
  assert.equal(form.dirty, true)
})

test('global settings preserve typed values and reject duplicate keys', () => {
  const form = globals()
  const data = { links: ['home'], enabled: true, limit: 3, name: 'Site' }
  form.load(JSON.stringify(data))
  assert.deepEqual(JSON.parse(form.serialize()), data)
  form.rows.push(form.rows[0])
  assert.throws(() => form.serialize(), /unique/)
})
