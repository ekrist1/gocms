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
  form.editingSection = group
  form.selected = { handle: 'extra', field: { type: 'text' } }
  form.$refs = { fieldEditor: { close() {} } }
  form.applyField()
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

test('theme selection persists and a live preview posts blank fields without saving', async (t) => {
  const { window } = new JSDOM(
    `<html><body x-data="{}">
 <select data-theme-picker><option value="system">System</option><option value="dark">Dark</option><option value="light">Light</option></select>
 <form x-data="publish" data-preview="/cp/collections/blog/preview" data-tab="0" data-published="true">
 <input name="_token" value="example">
 <input name="field[title]" value="Not saved">
 <input name="seo[title]" value="">
 <input type="checkbox" name="published" x-model="published" value="true">
 <button type="button" @click="live=true; refresh()">Live preview</button>
 <iframe sandbox="" x-ref="page"></iframe>
 </form></body></html>`,
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  const requests = []
  window.fetch = async (url, opts) => {
    requests.push([url, opts])
    return { ok: true, text: async () => '<html><body>Not saved</body></html>' }
  }
  window.eval(
    fs.readFileSync(new URL('../public/theme.js', import.meta.url), 'utf8'),
  )
  window.eval(bundle)
  await new Promise((resolve) => setTimeout(resolve, 10))
  const doc = window.document
  const picker = doc.querySelector('select')
  picker.value = 'dark'
  picker.dispatchEvent(new window.Event('change'))
  assert.equal(window.localStorage.getItem('gocms.theme'), 'dark')
  doc.querySelector('button').click()
  await new Promise((resolve) => setTimeout(resolve, 10))
  assert.equal(requests.length, 1)
  const [url, opts] = requests[0]
  assert.equal(url, '/cp/collections/blog/preview')
  assert.equal(opts.body.get('seo[title]'), '')
  assert.equal(opts.body.get('published'), 'true')
  assert.equal(opts.body.get('_token'), 'example')
  assert.match(doc.querySelector('iframe').srcdoc, /data-theme="dark"/)
  picker.value = 'light'
  picker.dispatchEvent(new window.Event('change'))
  await new Promise((resolve) => setTimeout(resolve, 10))
  assert.match(doc.querySelector('iframe').srcdoc, /data-theme="light"/)
})

test('delete waits for modal confirmation and respects cancel', async (t) => {
  const { window } = new JSDOM(
    '<form data-confirm="Delete article?"><button>Delete</button></form>',
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  const doc = window.document
  let submissions = 0
  window.HTMLFormElement.prototype.submit = () => submissions++
  window.HTMLDialogElement.prototype.showModal = function () {
    this.open = true
  }
  window.HTMLDialogElement.prototype.close = function () {
    this.open = false
    this.dispatchEvent(new window.Event('close'))
  }
  window.eval(bundle)
  const button = doc.querySelector('button')
  button.click()
  assert.equal(doc.querySelector('dialog h2').textContent, 'Delete article?')
  assert.equal(doc.activeElement.textContent, 'Cancel')
  doc.activeElement.click()
  await Promise.resolve()
  assert.equal(doc.querySelector('dialog'), null)
  assert.equal(submissions, 0)
  button.click()
  doc.querySelector('dialog [type=submit]').click()
  await Promise.resolve()
  assert.equal(submissions, 1)
})
