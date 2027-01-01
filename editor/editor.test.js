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
  doc.querySelector('.add-block').click()
  await new Promise((resolve) => setTimeout(resolve, 20))
  const option = [...doc.querySelectorAll('.slash-menu [role=option]')].find(
    (el) => el.querySelector('b').textContent === 'Pull quote',
  )
  option.click()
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

test('the asset field keeps stored formats and respects its limit', async (t) => {
  const item = (path) => ({
    ref: 'media::' + path,
    path,
    name: path,
    image: false,
    mime: 'text/plain',
    size: 1,
  })
  const { window } = new JSDOM(
    `<form x-data="{}">
      <div id="bare" x-data="assetField" data-value='["a.txt"]' data-multiple="true" data-container="media" data-max="2"><input type="hidden" name="bare" :value="value"></div>
      <div id="one" x-data="assetField" data-value='"media::a.txt"' data-multiple="false" data-container="" data-max="1"><input type="hidden" name="one" :value="value"></div>
    </form>`,
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  window.eval(bundle)
  const tick = () => new Promise((resolve) => setTimeout(resolve, 5))
  await tick()
  const doc = window.document
  const data = (id) => window.Alpine.$data(doc.getElementById(id))
  const value = (name) => JSON.parse(doc.querySelector(`[name=${name}]`).value)
  assert.deepEqual(value('bare'), ['a.txt'])
  data('bare').add([item('b.txt'), item('b.txt'), item('c.txt')])
  data('one').add([item('b.txt')])
  await tick()
  assert.deepEqual(value('bare'), ['a.txt', 'b.txt'])
  assert.equal(value('one'), 'media::b.txt')
  data('bare').move(1, 0)
  data('one').remove(0)
  await tick()
  assert.deepEqual(value('bare'), ['b.txt', 'a.txt'])
  assert.equal(value('one'), '')
})

test('editing keeps alignment, tables, asset images and unknown set values', async (t) => {
  const source = [
    {
      type: 'paragraph',
      attrs: { textAlign: 'center' },
      content: [
        { type: 'text', text: 'Hi', marks: [{ type: 'small' }] },
        { type: 'text', text: '' },
      ],
    },
    { type: 'image', attrs: { src: 'asset::media::a.jpg', alt: 'A' } },
    {
      type: 'table',
      content: [
        {
          type: 'tableRow',
          content: [
            {
              type: 'tableCell',
              attrs: { colspan: 2 },
              content: [{ type: 'paragraph' }],
            },
          ],
        },
      ],
    },
    {
      type: 'set',
      attrs: { id: 'x', values: { type: 'gallery', rows: [{ a: 1 }] } },
    },
  ]
  const { window } = new JSDOM(
    '<form><div class="bard" data-sets="{}"><textarea name="content"></textarea></div></form>',
    {
      runScripts: 'outside-only',
      pretendToBeVisual: true,
      url: 'https://test.local',
    },
  )
  t.after(() => window.close())
  const area = window.document.querySelector('textarea')
  area.value = JSON.stringify(source)
  window.eval(bundle)
  assert.equal(area.hidden, true, 'the document opens in the visual editor')
  const original = area.value
  await new Promise((resolve) => setTimeout(resolve, 10))
  assert.equal(area.value, original, 'opening a document does not change it')
  window.document.querySelector('button[title="Duplicate set"]').click()
  const out = JSON.parse(area.value)
  assert.equal(out[0].attrs.textAlign, 'center')
  assert.equal(out[0].content[0].marks[0].type, 'small')
  assert.equal(out[1].attrs.src, 'asset::media::a.jpg')
  assert.equal(out[2].content[0].content[0].attrs.colspan, 2)
  assert.deepEqual(out[3].attrs.values, source[3].attrs.values)
  assert.equal(out.length, 5)
  assert.notEqual(out[4].attrs.id, 'x')
})
