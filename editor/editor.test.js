import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { JSDOM } from 'jsdom'
import globals from './globals.ts'
import { redirects, terms, users } from './forms.ts'
import { slug } from './text.ts'

const bundle = fs.readFileSync(
  new URL('../public/bard.js', import.meta.url),
  'utf8',
)

const tick = () => new Promise((resolve) => setTimeout(resolve, 10))
// jsdom lacks these browser features.
function addBrowserFeatures(window) {
  window.structuredClone = structuredClone
  const dialog = window.HTMLDialogElement.prototype
  dialog.showModal = function () {
    this.open = true
  }
  dialog.close = function () {
    this.open = false
    this.dispatchEvent(new window.Event('close'))
  }
}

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

test('blueprint editing keeps unknown settings and saves only valid fields', async (t) => {
  const catalog = [
    {
      ID: 4,
      Kind: 'Blueprint',
      Namespace: 'collections.blog',
      Handle: 'article',
      Title: 'Article',
      Data: {
        color: 'red',
        fields: [{ handle: 'title', field: { type: 'text', custom: true } }],
      },
    },
  ]
  const { window } = new JSDOM(
    `<input name="_token" value="secret"><cms-blueprint-builder heading="Blueprints" kind="Blueprint" action="/cp/blueprints" containers='[{"handle":"media","title":"Media"}]'></cms-blueprint-builder>`,
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  addBrowserFeatures(window)
  const sent = []
  window.fetch = async (url, { body }) => {
    sent.push([url, Object.fromEntries(body)])
    return { ok: false, url }
  }
  const el = window.document.querySelector('cms-blueprint-builder')
  el.setAttribute('catalog', JSON.stringify(catalog))
  window.eval(bundle)
  const find = (selector) => el.querySelector(selector)
  const click = async (button) => {
    button.click()
    await tick()
  }
  const input = async (label, value, event = 'input') => {
    const control = [...el.querySelectorAll('.field-editor label')]
      .find((l) => l.textContent.trim().startsWith(label))
      .querySelector('input,select,textarea')
    control.value = value
    control.dispatchEvent(new window.Event(event, { bubbles: true }))
    await tick()
  }
  const submit = async (form) => {
    form.dispatchEvent(
      new window.Event('submit', { bubbles: true, cancelable: true }),
    )
    await tick()
  }
  await tick()
  await click(find('.catalog-row'))
  assert.equal(el.dataset.dirty, 'false')

  // Choosing a type opens the field with a name and handle that are ready to use.
  const picker = () => window.document.querySelector('cms-field-type-picker')
  const search = async (text) => {
    const box = picker().querySelector('input')
    box.value = text
    box.dispatchEvent(new window.Event('input', { bubbles: true }))
    await tick()
  }
  const options = () =>
    [...picker().querySelectorAll('[role=option]')].map((o) => o.id)
  const key = async (key) => {
    picker()
      .querySelector('input')
      .dispatchEvent(new window.KeyboardEvent('keydown', { key, bubbles: true }))
    await tick()
  }
  const field = (name) => find(`.field-editor [name=${name}]`)
  await click(find('.builder-tools button'))
  await search('zzz')
  assert.deepEqual(options(), [])
  await key('Enter')
  assert.ok(picker(), 'nothing to choose')
  await search('price')
  assert.deepEqual(options(), ['type-float'])
  await search('')
  await key('ArrowDown')
  await key('Enter')
  assert.equal(picker(), null)
  assert.deepEqual(
    [field('display').value, field('handle').value],
    ['Long text', 'long_text'],
  )

  // Another type replaces a name that only said the old one.
  await click(find('.change-type'))
  await click(picker().querySelector('#type-assets'))
  assert.equal(field('handle').value, 'files_and_images')
  await input('Name', 'Title')
  await submit(find('.field-editor form'))
  assert.match(find('.field-editor .field-error').textContent, /already in use/)
  await input('Name', 'Blåbær på øya')
  assert.equal(field('handle').value, 'blabaer_pa_oya')
  await input('Name', 'Cover photo')
  assert.equal(field('handle').value, 'cover_photo')
  await input('Maximum files', '2', 'change')
  await input('Container', 'media', 'change')
  await submit(find('.field-editor form'))
  assert.equal(el.dataset.dirty, 'true')

  // A handle in use gets a number, and cancelling adds nothing.
  await click(find('.builder-tools button'))
  await click(picker().querySelector('#type-text'))
  await input('Handle', 'own')
  await input('Name', 'Other')
  assert.equal(field('handle').value, 'own', 'a typed handle stays')
  await click(find('.change-type'))
  await click(picker().querySelector('[aria-label=Close]'))
  assert.equal(picker(), null)
  await click(
    [...el.querySelectorAll('.field-editor footer button')].find(
      (b) => b.textContent.trim() === 'Cancel',
    ),
  )
  assert.equal(el.querySelectorAll('.grip').length, 2)

  const grip = el.querySelectorAll('.grip')[1]
  grip.dispatchEvent(
    new window.KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }),
  )
  await tick()
  assert.equal(window.document.activeElement, el.querySelector('.grip'))

  await submit(find('#definition'))
  const [url, form] = sent[0]
  assert.equal(url, '/cp/blueprints')
  assert.equal(form._token, 'secret')
  assert.deepEqual(
    [form.kind, form.id, form.handle, form.namespace],
    ['Blueprint', '4', 'article', 'collections.blog'],
  )
  const data = JSON.parse(form.data_json)
  assert.equal(data.color, 'red')
  const [cover, title] = data.tabs.main.sections[0].fields
  assert.deepEqual(cover, {
    handle: 'cover_photo',
    field: {
      type: 'assets',
      display: 'Cover photo',
      width: 100,
      max_items: 2,
      container: 'media',
    },
  })
  assert.equal(title.field.custom, true)
  assert.match(find('.notice.failure').textContent, /Could not save/)
  assert.equal(el.catalog[0].Data.fields.length, 1, 'the list is unchanged')
})

test('global values are checked before they are saved', () => {
  const form = globals()
  form.load('{"limit":3}')
  form.rows[0].value = 'many'
  assert.throws(() => form.serialize(), /number/)
  form.load('{"name":"Site"}')
  form.retype(form.rows[0], 'Data')
  assert.deepEqual(JSON.parse(form.serialize()), { name: 'Site' })
  form.rows[0].value = '{'
  assert.throws(() => form.serialize(), /JSON/)
})

test('dialogs start empty and keep what a row holds', () => {
  const blank = { id: '', title: '', slug: '', description: '', seo: {} }
  assert.deepEqual(terms().read(), blank)
  assert.deepEqual(terms().read('{"id":"1","title":"Go"}'), { ...blank, id: '1', title: 'Go' })
  assert.deepEqual(users().read('{"id":"2","roles":null}').roles, [])
  const list = terms()
  list.q = ' GO '
  assert.equal(list.matches({ dataset: { search: 'golang' } }), true)
  assert.equal(list.matches({ dataset: { search: 'rust' } }), false)
})

test('a redirect keeps its settings in the dialog', () => {
  const list = redirects()
  const saved = { id: 'x', source: '/a', destination: '/b', type: 302, match_type: 'exact', description: 'why', enabled: false }
  assert.deepEqual(list.read(JSON.stringify(saved)), { ...saved, type: '302' })
  assert.equal(list.read().enabled, true)
  assert.equal(slug('Ærlige Ønsker!', '-'), 'aerlige-onsker')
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
  addBrowserFeatures(window)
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
    `<form>
      <cms-asset-field name="bare" value='["a.txt"]' multiple container="media" max="2"></cms-asset-field>
      <cms-asset-field name="one" value='"media::a.txt"'></cms-asset-field>
      <cms-asset-field name="none" value="null" multiple></cms-asset-field>
    </form>`,
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  window.eval(bundle)
  await tick()
  const doc = window.document
  const form = doc.querySelector('form')
  const value = (name) => JSON.parse(new window.FormData(form).get(name))
  const field = (name) => doc.querySelector(`cms-asset-field[name=${name}]`)
  const seen = []
  form.addEventListener('input', (e) =>
    seen.push(e.target.name + ' ' + JSON.stringify(value(e.target.name))),
  )
  assert.deepEqual(value('bare'), ['a.txt'])
  assert.equal(value('one'), 'media::a.txt')
  assert.deepEqual(value('none'), [])
  await field('bare').add([item('b.txt'), item('b.txt'), item('c.txt')])
  await field('one').add([item('b.txt')])
  assert.deepEqual(value('bare'), ['a.txt', 'b.txt'])
  assert.equal(value('one'), 'media::b.txt')
  assert.equal(field('bare').querySelector('.asset-actions'), null, 'full')
  field('bare').querySelector('[title="Move down"]').click()
  field('one').querySelector('[title="Remove"]').click()
  await tick()
  assert.deepEqual(value('bare'), ['b.txt', 'a.txt'])
  assert.equal(value('one'), '')
  // The form hears about each change after its value is in place.
  assert.deepEqual(seen, [
    'bare ["a.txt","b.txt"]',
    'one "media::b.txt"',
    'bare ["b.txt","a.txt"]',
    'one ""',
  ])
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

const ratingScript = `customElements.define('rating-field', class extends HTMLElement {
  connectedCallback() { this.shown = JSON.stringify([this.value, this.config.stars, this.getAttribute('aria-label')]) }
  choose(detail) { this.dispatchEvent(new CustomEvent('cms-change', { detail, bubbles: true })) }
})`

test('elements of other packages edit entry fields and fields in sets', async (t) => {
  const sets = {
    review: {
      display: 'Review',
      fields: [{ handle: 'score', field: { type: 'rating', display: 'Score' } }],
    },
  }
  const content = [
    { type: 'set', attrs: { id: 's', enabled: true, values: { type: 'review', score: 2 } } },
  ]
  const { window } = new JSDOM('<form></form>', {
    runScripts: 'outside-only',
    pretendToBeVisual: true,
    url: 'https://test.local',
  })
  t.after(() => window.close())
  addBrowserFeatures(window)
  const doc = window.document
  const form = doc.querySelector('form')
  form.dataset.fieldTypes = JSON.stringify({
    rating: { element: 'rating-field', config: { stars: 5 } },
  })
  form.innerHTML = `<cms-field element="rating-field" label="Rating" input-id="f"><input type="hidden" name="rating" value='{"n":1}'></cms-field>
    <div class="bard" x-ignore><textarea name="content"></textarea></div>`
  form.querySelector('cms-field').setAttribute('config', '{"stars":3}')
  form.querySelector('.bard').dataset.sets = JSON.stringify(sets)
  form.querySelector('textarea').value = JSON.stringify(content)
  let inputs = 0
  form.addEventListener('input', () => inputs++)
  const data = (name) => JSON.parse(new window.FormData(form).get(name))

  window.eval(bundle)
  await tick()
  assert.deepEqual(data('rating'), { n: 1 }, 'the value is kept without the script')
  assert.equal(doc.querySelector('rating-field'), null)

  window.eval(ratingScript)
  await tick()
  const own = doc.querySelector('cms-field rating-field')
  assert.equal(own.id, 'f')
  assert.equal(own.shown, '[{"n":1},3,"Rating"]')
  own.value.n = 9
  assert.deepEqual(data('rating'), { n: 1 }, 'only reported values are stored')
  const before = inputs
  own.choose({ n: 2 })
  assert.deepEqual(data('rating'), { n: 2 })
  assert.equal(inputs, before + 1)
  const inner = doc.createElement('rating-field')
  inner.config = {}
  own.append(inner)
  inner.choose(7)
  assert.deepEqual(data('rating'), { n: 2 }, 'fields inside a field are ignored')
  own.choose(undefined)
  assert.equal(data('rating'), null)

  const inSet = doc.querySelector('.set-card rating-field')
  assert.equal(inSet.shown, '[2,5,"Score"]')
  inSet.choose(4)
  assert.equal(data('content')[0].attrs.values.score, 4)
  assert.equal(doc.querySelector('.set-card rating-field'), inSet, 'it is not drawn again')
})

test('the blueprint editor offers types of other packages with their settings', async (t) => {
  const types = [
    {
      handle: 'rating',
      label: 'Star rating',
      icon: 'Star',
      settings: [
        { handle: 'stars', label: 'Number of stars', type: 'integer', default: 5 },
        { handle: 'half', label: 'Allow halves', type: 'toggle', default: true },
        {
          handle: 'look',
          label: 'Look',
          type: 'select',
          options: [
            { value: 'a', label: 'A' },
            { value: 'b', label: 'B' },
          ],
        },
      ],
    },
  ]
  const { window } = new JSDOM(
    '<cms-blueprint-builder kind="Blueprint"></cms-blueprint-builder>',
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  addBrowserFeatures(window)
  const el = window.document.querySelector('cms-blueprint-builder')
  el.setAttribute('types', JSON.stringify(types))
  el.setAttribute(
    'catalog',
    JSON.stringify([
      {
        ID: 1,
        Kind: 'Blueprint',
        Namespace: 'collections.a',
        Handle: 'a',
        Title: 'A',
        Data: { fields: [{ handle: 'score', field: { type: 'rating' } }] },
      },
    ]),
  )
  window.eval(bundle)
  await tick()
  el.querySelector('.catalog-row').click()
  await tick()
  assert.ok(el.querySelector('.field-title cms-icon[name=Star], cms-icon[name=Star]'))
  el.querySelector('.field-title').click()
  await tick()
  const control = (label) =>
    [...el.querySelectorAll('.field-editor label')]
      .find((l) => l.textContent.trim().startsWith(label))
      .querySelector('input,select')
  const change = async (label, set) => {
    set(control(label))
    control(label).dispatchEvent(new window.Event('change', { bubbles: true }))
    await tick()
  }
  assert.equal(
    el.querySelector('.change-type').textContent.trim(),
    'Star rating',
  )
  assert.equal(control('Number of stars').placeholder, '5')
  assert.equal(control('Allow halves').checked, true)
  await change('Number of stars', (c) => (c.value = '0'))
  await change('Allow halves', (c) => (c.checked = false))
  await change('Look', (c) => (c.value = 'b'))
  el.querySelector('.field-editor form').dispatchEvent(
    new window.Event('submit', { bubbles: true, cancelable: true }),
  )
  await tick()
  el.querySelector('.field-title').click()
  await tick()
  assert.equal(control('Number of stars').value, '0')
  assert.equal(control('Allow halves').checked, false)
  assert.equal(control('Look').value, 'b')
})

test('the menu editor moves items with their children and saves the tree', async (t) => {
  const items = [
    { id: '1', entry: 'home' },
    {
      id: '2',
      title: 'Shop',
      url: '/shop',
      data: { icon: 'bag' },
      children: [
        { id: '3', title: 'New', url: '/shop/new' },
        { id: '4', title: 'Sale', url: '/shop/sale' },
      ],
    },
    { id: '5', entry: 'gone' },
  ]
  const entry = { id: 'home', title: 'Welcome', collection: 'pages', url: '/', status: 'published' }
  const about = { id: 'about', title: 'About', collection: 'pages', url: '/about', status: 'draft' }
  const { window } = new JSDOM(
    `<body data-cp="/cp"><input name="_token" value="secret"><cms-navigation-editor heading="Main" handle="main" max-depth="2" editable configurable></cms-navigation-editor>`,
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  addBrowserFeatures(window)
  const sent = []
  window.fetch = async (url, { body }) => {
    const data = body && JSON.parse(body)
    sent.push([url, data])
    return { ok: true, json: async () => (data ? { items: data.items } : [about]) }
  }
  const el = window.document.querySelector('cms-navigation-editor')
  el.setAttribute('items', JSON.stringify(items))
  el.setAttribute('entries', JSON.stringify([entry]))
  window.eval(bundle)
  await tick()
  const shown = () =>
    [...el.querySelectorAll('.menu-row')].map(
      (r) =>
        r.style.getPropertyValue('--depth') +
        r.querySelector('.field-title span').textContent,
    )
  const press = async (name, key) => {
    const row = shown().findIndex((r) => r.slice(1) === name)
    el.querySelectorAll('.grip')[row].dispatchEvent(
      new window.KeyboardEvent('keydown', { key, bubbles: true }),
    )
    await tick()
    return shown()
  }
  assert.deepEqual(shown(), ['0Welcome', '0Shop', '1New', '1Sale', '0Missing entry'])
  assert.match(el.textContent, /Entry deleted/)
  assert.equal(el.dataset.dirty, 'false')

  assert.deepEqual(await press('Shop', 'ArrowUp'), ['0Shop', '1New', '1Sale', '0Welcome', '0Missing entry'])
  assert.equal(window.document.activeElement, el.querySelector('.grip'))
  assert.deepEqual(await press('Shop', 'ArrowDown'), ['0Welcome', '0Shop', '1New', '1Sale', '0Missing entry'])
  await press('Shop', 'ArrowRight')
  assert.equal(shown()[1], '0Shop', 'two levels below Welcome would be three')
  assert.deepEqual(await press('Sale', 'ArrowLeft'), ['0Welcome', '0Shop', '1New', '0Sale', '0Missing entry'])
  assert.deepEqual(await press('Sale', 'ArrowRight'), ['0Welcome', '0Shop', '1New', '1Sale', '0Missing entry'])
  assert.deepEqual(await press('New', 'ArrowLeft'), ['0Welcome', '0Shop', '1Sale', '0New', '0Missing entry'])
  assert.deepEqual(await press('New', 'ArrowUp'), ['0Welcome', '0New', '0Shop', '1Sale', '0Missing entry'])

  // Dragging: jsdom has no layout, so rows get boxes here.
  const rows = () => [...el.querySelectorAll('.menu-row')]
  const drag = async (from, to, x, y) => {
    rows().forEach((r, i) => {
      r.getBoundingClientRect = () => ({ top: i * 50, height: 50, left: 0 })
      r.parentElement.getBoundingClientRect = () => ({ left: 0 })
    })
    const fire = (target, type) =>
      target.dispatchEvent(
        new window.MouseEvent(type, { bubbles: true, cancelable: true, clientX: x, clientY: y }),
      )
    fire(el.querySelectorAll('.grip')[from], 'dragstart')
    fire(rows()[to], 'dragover')
    fire(rows()[to], 'drop')
    await tick()
    return shown()
  }
  assert.deepEqual(await drag(1, 2, 40, 140), ['0Welcome', '0Shop', '1New', '1Sale', '0Missing entry'], 'into Shop')
  assert.deepEqual(await drag(1, 0, 90, 10), ['0Shop', '1New', '1Sale', '0Welcome', '0Missing entry'], 'nothing can be below nothing')
  assert.deepEqual(await drag(0, 3, 40, 190), ['0Welcome', '0Shop', '1New', '1Sale', '0Missing entry'], 'the limit keeps Shop out of Welcome')

  // Adding an entry, and removing one.
  const button = (title, i) => rows()[i].querySelector(`[title="${title}"]`)
  button('Add entries below', 0).click()
  await tick()
  el.querySelector('.picker-list button').click()
  await tick()
  assert.deepEqual(shown().slice(0, 2), ['0Welcome', '1About'])
  assert.match(el.textContent, /Hidden: draft/)
  assert.equal(button('Add entries below', 1), null)
  button('Remove', 5).click()
  await tick()
  el.querySelector('.save-menu').click()
  await tick()
  assert.equal(el.dataset.dirty, 'false')
  assert.match(el.textContent, /Menu saved/)
  assert.deepEqual(sent.at(-1), [
    '/cp/navigation/main',
    {
      items: [
        { id: '1', entry: 'home', children: [{ entry: 'about', children: [] }] },
        {
          id: '2',
          title: 'Shop',
          url: '/shop',
          data: { icon: 'bag' },
          children: [
            { id: '3', title: 'New', url: '/shop/new', children: [] },
            { id: '4', title: 'Sale', url: '/shop/sale', children: [] },
          ],
        },
      ],
    },
  ])

  // Editing keeps data that other code put there.
  rows()[2].querySelector('.field-title').click()
  const dialog = window.document.querySelector('body > dialog')
  const inputs = dialog.querySelectorAll('input')
  inputs[1].value = 'shop'
  dialog.querySelector('form').reportValidity = () => false
  dialog.querySelector('form').dispatchEvent(new window.Event('submit', { cancelable: true }))
  assert.ok(dialog.isConnected, 'a bad address is refused')
  inputs[1].value = ''
  inputs[2].checked = true
  dialog.querySelector('form').dispatchEvent(new window.Event('submit', { cancelable: true }))
  await tick()
  assert.equal(el.dataset.dirty, 'true')
  el.querySelector('.save-menu').click()
  await tick()
  const shop = sent.at(-1)[1].items[1]
  assert.deepEqual([shop.url, shop.data], ['', { icon: 'bag', new_tab: true }])
})

test('relation fields search, keep the order and respect their limit', async (t) => {
  const item = (id, title, status = '') => ({ id, title, collection: 'tags', url: '/' + id, status })
  const { window } = new JSDOM(
    `<body data-cp="/cp"><form>
      <cms-relation-field name="tags" source="terms" from="tags,moods" site="no" multiple max="3" value='["go","lost"]' items='${JSON.stringify([item('go', 'Go')])}'></cms-relation-field>
      <cms-relation-field name="one" source="entries" value='"a"' items='${JSON.stringify([item('a', 'First', 'draft')])}'></cms-relation-field>
    </form></body>`,
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  addBrowserFeatures(window)
  const asked = []
  let answer = [item('go', 'Go'), item('web', 'Web'), item('db', 'Databases')]
  window.fetch = async (url) => {
    asked.push(url)
    return { ok: true, json: async () => answer }
  }
  let changes = 0
  window.document.querySelector('form').addEventListener('input', () => changes++)
  window.eval(bundle)
  await tick()
  const [tags, one] = window.document.querySelectorAll('cms-relation-field')
  const stored = (el) => JSON.parse(el.querySelector('[type=hidden]').value)
  const box = (el) => el.querySelector('[role=combobox]')
  const key = async (el, key) => {
    const event = new window.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })
    box(el).dispatchEvent(event)
    await tick()
    return event
  }
  assert.deepEqual(stored(tags), ['go', 'lost'])
  assert.match(tags.querySelector('.missing').textContent, /lost/)
  assert.equal(asked.length, 0, 'nothing is fetched until it is needed')

  box(tags).click()
  await tick()
  assert.match(asked[0], /^\/cp\/term-search\?q=&site=no&in=tags&in=moods$/)
  box(tags).value = 'we'
  box(tags).dispatchEvent(new window.Event('input', { bubbles: true }))
  await new Promise((done) => setTimeout(done, 200))
  assert.match(asked[1], /q=we/)
  assert.equal(changes, 0, 'searching is not a change')
  await key(tags, 'ArrowDown')
  assert.equal((await key(tags, 'Enter')).defaultPrevented, true)
  assert.deepEqual(stored(tags), ['go', 'lost', 'web'])
  assert.equal(changes, 1)
  assert.equal(box(tags), null, 'the field is full')
  tags.querySelector('[aria-label="Remove lost"]').click()
  await tick()
  assert.deepEqual(stored(tags), ['go', 'web'])

  answer = [item('b', 'Second', 'published')]
  box(one).click()
  await tick()
  await key(one, 'Escape')
  assert.equal(one.querySelector('[role=listbox]'), null)
  await key(one, 'ArrowDown')
  await key(one, 'Enter')
  assert.equal(stored(one), 'b', 'a single field replaces its item')
  assert.equal(one.querySelector('[role=listbox]'), null)
  one.querySelector('[aria-label="Remove Second"]').click()
  await tick()
  assert.equal(stored(one), '')
})

const input = (window, el, value) => {
  if (typeof value === 'boolean') el.checked = value
  else el.value = value
  el.dispatchEvent(new window.Event('input', { bubbles: true }))
}

test('grids, groups and replicators are edited as forms and keep what they do not know', async (t) => {
  const text = (handle, extra) => ({ handle, field: { type: 'text', ...extra } })
  const sets = {
    main: {
      sets: {
        hero: {
          display: 'Hero',
          fields: [
            text('heading', { default: 'Hello' }),
            { handle: 'colors', field: { type: 'checkboxes', options: { r: 'Red', g: 'Green' } } },
            { handle: 'hours', field: { type: 'grid', max_rows: 2, fields: [text('day')] } },
            { handle: 'body', field: { type: 'bard' } },
            { handle: 'tags', field: { type: 'terms', taxonomies: ['tags'] } },
            { handle: 'odd', field: { type: 'text' } },
          ],
        },
        quote: { display: 'Quote', fields: [{ handle: 'place', field: { type: 'group', fields: [text('city')] } }] },
      },
    },
  }
  const value = [
    { id: '1', type: 'hero', enabled: true, heading: 'One', colors: ['g', 'old'], tags: ['go'], odd: { a: 1 }, extra: 5 },
    { id: '2', type: 'removed', text: 'kept' },
  ]
  const { window } = new JSDOM(
    `<body data-cp="/cp"><form data-site="no"><cms-form-control handle="blocks" label="Blocks" input-id="f-blocks"><input type="hidden" name="b"></cms-form-control></form></body>`,
    { runScripts: 'outside-only', pretendToBeVisual: true, url: 'https://test.local' },
  )
  t.after(() => window.close())
  addBrowserFeatures(window)
  const asked = []
  window.fetch = async (url) => {
    asked.push(url)
    return { ok: true, json: async () => [{ id: 'go', title: 'Golang', collection: 'tags', url: '', status: '' }] }
  }
  const doc = window.document
  const host = doc.querySelector('cms-form-control')
  host.setAttribute('config', JSON.stringify({ type: 'replicator', sets }))
  host.setAttribute('problems', JSON.stringify({ 'blocks.0.heading': ['Too short.'] }))
  const hidden = host.querySelector('input')
  hidden.value = JSON.stringify(value)
  let changes = 0
  doc.querySelector('form').addEventListener('input', () => changes++)
  window.eval(bundle)
  await tick()
  await tick()
  const stored = () => JSON.parse(hidden.value)
  const rows = () => [...host.querySelectorAll(':scope > cms-nested-field > .nested > .nested-row')]
  const field = (row, name) =>
    [...row.querySelectorAll('.nested-field')].find((f) => f.querySelector('label').textContent.trim() === name)
  const press = async (el) => {
    el.click()
    await tick()
  }
  assert.deepEqual(stored(), value, 'showing the form changes nothing')
  assert.equal(changes, 0)
  assert.match(field(rows()[0], 'heading').textContent, /Too short/)
  assert.match(rows()[1].textContent, /no longer has this block/)
  assert.match(asked[0], /^\/cp\/term-search\?site=no&in=tags&id=go$/)
  assert.match(field(rows()[0], 'tags').textContent, /Golang/)

  input(window, field(rows()[0], 'heading').querySelector('input'), 'Changed')
  await tick()
  assert.ok(changes > 0)
  assert.doesNotMatch(rows()[0].textContent, /Too short/)
  const boxes = field(rows()[0], 'colors').querySelectorAll('input')
  assert.deepEqual([...boxes].map((b) => b.checked), [false, true, true])
  input(window, boxes[0], true)
  const odd = field(rows()[0], 'odd').querySelector('textarea')
  input(window, odd, '{"a":')
  assert.deepEqual(stored()[0].odd, { a: 1 }, 'half-typed JSON is not stored')
  input(window, odd, '{"a":2}')
  await tick()
  assert.deepEqual(stored()[0], { ...value[0], heading: 'Changed', colors: ['r', 'g', 'old'], odd: { a: 2 } })

  // A grid in a replicator, up to its limit.
  const hours = field(rows()[0], 'hours')
  const add = () => hours.querySelector('.nested-add')
  await press(add())
  input(window, hours.querySelector('.nested-row input'), 'Monday')
  await press(add())
  assert.equal(add(), null)
  assert.deepEqual(stored()[0].hours.map((r) => r.day), ['Monday', undefined])
  assert.ok(stored()[0].hours[0].id)

  // Typing after a move lands in the row that moved.
  const heading = field(rows()[0], 'heading').querySelector('input')
  await press(rows()[0].querySelector('[title="Move down"]'))
  assert.equal(stored()[1].type, 'hero')
  assert.ok(rows()[1].contains(heading), 'the control moves with its row')
  input(window, heading, 'Moved')
  await tick()
  assert.equal(stored()[1].heading, 'Moved')
  assert.deepEqual(stored()[0], value[1])

  await press(rows()[1].querySelector('[title="Hide from the page"]'))
  assert.equal(stored()[1].enabled, false)
  await press(rows()[1].querySelector(':scope > header [title="Duplicate"]'))
  assert.equal(stored().length, 3)
  assert.notEqual(stored()[2].id, stored()[1].id)
  await press(rows()[1].querySelector(':scope > header [title="Remove"]'))
  assert.equal(stored().length, 2)

  const adder = host.querySelector(':scope > cms-nested-field > .nested > .nested-adder')
  await press(adder.querySelector('.nested-add'))
  await press([...adder.querySelectorAll('.nested-menu button')].find((b) => /Quote/.test(b.textContent)))
  const last = rows().at(-1)
  input(window, field(last, 'place').querySelector('input'), 'Oslo')
  assert.deepEqual(stored().at(-1).place, { city: 'Oslo' })
  assert.equal(stored().at(-1).type, 'quote')
  await press(adder.querySelector('.nested-add'))
  await press([...adder.querySelectorAll('.nested-menu button')].find((b) => /Hero/.test(b.textContent)))
  assert.equal(stored().at(-1).heading, 'Hello', 'defaults are filled in')
})

test('sets in rich text use the same fields, and undo reaches them', async (t) => {
  const sets = {
    card: {
      display: 'Card',
      fields: [
        { handle: 'kinds', field: { type: 'checkboxes', options: ['a', 'b'] } },
        { handle: 'links', field: { type: 'entries', max_items: 1 } },
        { handle: 'rows', field: { type: 'grid', fields: [{ handle: 'n', field: { type: 'integer' } }] } },
      ],
    },
  }
  const body = [{ type: 'set', attrs: { id: 'x', enabled: true, values: { type: 'card', kinds: ['a'], links: 'e1', rows: [{ n: 1 }] } } }]
  const { window } = new JSDOM(`<body data-cp="/cp"><form><div class="bard"><textarea name="content"></textarea></div></form></body>`, {
    runScripts: 'outside-only',
    pretendToBeVisual: true,
    url: 'https://test.local',
  })
  t.after(() => window.close())
  addBrowserFeatures(window)
  window.fetch = async () => ({ ok: true, json: async () => [{ id: 'e1', title: 'Linked', collection: 'blog', url: '/l', status: 'published' }] })
  const doc = window.document
  doc.querySelector('.bard').dataset.sets = JSON.stringify(sets)
  doc.querySelector('textarea').value = JSON.stringify(body)
  window.eval(bundle)
  await tick()
  await tick()
  const values = () => JSON.parse(doc.querySelector('textarea[name=content]').value).find((n) => n.type === 'set').attrs.values
  const card = doc.querySelector('.set-card')
  assert.doesNotMatch(card.textContent, /JSON/)
  assert.match(card.textContent, /Linked/)
  input(window, card.querySelectorAll('.check-list input')[1], true)
  assert.deepEqual(values().kinds, ['a', 'b'])
  input(window, card.querySelector('.nested-row input'), '7')
  await tick()
  assert.deepEqual(values().rows, [{ n: 7 }])
  card.querySelector('[title="Remove"][aria-label="Remove Linked"]').click()
  await tick()
  await tick()
  assert.equal(values().links, '')
  assert.equal(card.isConnected, true, 'the block is not built again while typing')
  doc.querySelector('.bard-bar [title=Undo]').click()
  await tick()
  await tick()
  assert.deepEqual(values().kinds, ['a'])
  assert.equal(card.querySelectorAll('.check-list input')[1].checked, false)
  assert.equal(card.querySelector('.nested-row input').value, '1')
})

test('the blueprint editor opens fields to edit the fields and blocks inside them', async (t) => {
  const { window } = new JSDOM('<cms-blueprint-builder kind="Blueprint"></cms-blueprint-builder>', {
    runScripts: 'outside-only',
    url: 'https://test.local',
  })
  t.after(() => window.close())
  addBrowserFeatures(window)
  let sent
  window.fetch = async (_, { body }) => {
    sent = JSON.parse(body.get('data_json'))
    return { ok: false, url: '' }
  }
  const el = window.document.querySelector('cms-blueprint-builder')
  el.setAttribute(
    'catalog',
    JSON.stringify([
      {
        ID: 1, Kind: 'Blueprint', Namespace: 'collections.a', Handle: 'a', Title: 'A',
        Data: {
          fields: [
            { handle: 'blocks', field: { type: 'replicator', sets: { group: { odd: 1, sets: { hero: { icon: 'kept', fields: [{ handle: 'title', field: { type: 'text' } }] } } } } } },
            { handle: 'title', field: { type: 'text' } },
          ],
        },
      },
    ]),
  )
  window.eval(bundle)
  await tick()
  const press = async (selector) => {
    ;(typeof selector === 'string' ? el.querySelector(selector) : selector).click()
    await tick()
    await tick()
  }
  const submit = async (selector) => {
    el.querySelector(selector).dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }))
    await tick()
    await tick()
  }
  await press('.catalog-row')
  await press('.inside-pill')
  assert.match(el.querySelector('.builder-section h2').textContent, /hero/)
  await press('.add-section')
  input(window, el.querySelector('.section-editor [name=display]'), 'Big quote')
  await submit('.section-editor form')
  assert.match(el.textContent, /big_quote/)

  // Add a grid to the new block, and a field in that.
  const pick = async (type) => {
    const picker = window.document.querySelector('cms-field-type-picker')
    picker.querySelector('#type-' + type).click()
    await tick()
    await tick()
  }
  const sections = () => [...el.querySelectorAll('.builder-section')]
  await press(sections().find((s) => /Big quote/.test(s.textContent)).querySelector('.builder-tools button'))
  await pick('grid')
  const handle = el.querySelector('.field-editor [name=handle]')
  input(window, handle, 'type')
  await submit('.field-editor form')
  assert.match(el.querySelector('.field-editor').textContent, /used by the field itself/)
  input(window, handle, 'lines')
  await submit('.field-editor form')
  assert.match(el.querySelector('.builder-trail').textContent, /Main.*blocks|Main[\s\S]*Rows/)
  await press('.builder-tools button')
  await pick('text')
  input(window, el.querySelector('.field-editor [name=handle]'), 'title')
  await submit('.field-editor form')
  await submit('#definition')
  const sets = sent.tabs.main.sections[0].fields[0].field.sets
  assert.equal(sets.group.odd, 1)
  assert.equal(sets.group.sets.hero.icon, 'kept')
  assert.equal(sets.big_quote.display, 'Big quote')
  assert.equal(sets.big_quote.fields[0].handle, 'lines')
  assert.equal(sets.big_quote.fields[0].field.fields[0].handle, 'title')
  assert.equal('set' in sets.big_quote, false)
})

test('messages about sets stay with them until the field changes', async (t) => {
  const sets = {
    card: {
      fields: [
        { handle: 'heading', field: { type: 'text' } },
        { handle: 'rows', field: { type: 'grid', fields: [{ handle: 'n', field: { type: 'text' } }] } },
      ],
    },
  }
  const set = (heading) => ({ type: 'set', attrs: { id: 'same', enabled: true, values: { type: 'card', heading, rows: [{ n: 'x' }] } } })
  const body = { type: 'doc', content: [set('one'), { type: 'blockquote', content: [{ type: 'paragraph' }, set('two')] }] }
  const { window } = new JSDOM(
    `<body><form><div class="bard" data-handle="body"><textarea name="body"></textarea></div></form></body>`,
    { runScripts: 'outside-only', pretendToBeVisual: true, url: 'https://test.local' },
  )
  t.after(() => window.close())
  addBrowserFeatures(window)
  const doc = window.document
  const root = doc.querySelector('.bard')
  root.dataset.sets = JSON.stringify(sets)
  root.dataset.problems = JSON.stringify({
    'body.content.1.content.1.attrs.values.heading': ['Too short.'],
    'body.content.0.attrs.values.rows.0.n': ['Not a number.'],
    'body.content.7.attrs.values.heading': ['Lost.'],
  })
  doc.querySelector('textarea').value = JSON.stringify(body)
  window.eval(bundle)
  await tick()
  await tick()
  const cards = () => [...doc.querySelectorAll('.set-card')]
  const has = (text) => cards().map((c) => c.textContent.includes(text))
  assert.deepEqual(has('Too short.'), [false, true])
  assert.deepEqual(has('Not a number.'), [true, false])
  assert.match(root.textContent, /Lost\./, 'a message without a place is still shown')

  // Hiding the set draws it again.
  cards()[1].querySelector('[title="Toggle visibility"]').click()
  await tick()
  assert.deepEqual(has('Too short.'), [false, true])
  input(window, cards()[1].querySelector('.set-field input'), 'longer')
  await tick()
  assert.deepEqual(has('Too short.'), [false, false])
  input(window, cards()[0].querySelector('.set-field input'), 'other')
  await tick()
  assert.deepEqual(has('Not a number.'), [true, false], 'other messages stay')
  input(window, cards()[0].querySelector('.nested-row input'), '5')
  await tick()
  await tick()
  assert.deepEqual(has('Not a number.'), [false, false])
})

test('custom sets can be created, ordered and given an icon, and built-in ones turned off', async (t) => {
  const { window } = new JSDOM(
    `<cms-blueprint-builder kind="Blueprint" shown-sets='["shown"]'></cms-blueprint-builder>`,
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  addBrowserFeatures(window)
  let sent
  window.fetch = async (_, { body }) => {
    sent = JSON.parse(body.get('data_json'))
    return { ok: false, url: '' }
  }
  const el = window.document.querySelector('cms-blueprint-builder')
  const sets = {
    callout: { display: 'Callout', fields: [] },
    shown: { display: 'Shown', fields: [] },
  }
  el.setAttribute(
    'catalog',
    JSON.stringify([
      { ID: 1, Kind: 'Blueprint', Namespace: 'collections.a', Handle: 'a', Title: 'A', Data: { fields: [{ handle: 'text', field: { type: 'bard', sets } }] } },
    ]),
  )
  window.eval(bundle)
  await tick()
  const settle = async () => {
    await tick()
    await tick()
  }
  const press = async (node) => {
    node.click()
    await settle()
  }
  const submit = async (selector) => {
    el.querySelector(selector).dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }))
    await settle()
  }
  await press(el.querySelector('.catalog-row'))
  // The field's own form leads to its sets too.
  await press(el.querySelector('.field-title'))
  const link = el.querySelector('.inside-link button')
  link.form.requestSubmit = () => link.form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }))
  await press(link)
  const cards = () => [...el.querySelectorAll('.builder-section')]
  const names = () => cards().map((c) => c.querySelector('h2 code').textContent)
  const card = (name) => cards()[names().indexOf(name)]
  assert.deepEqual(names(), ['callout', 'shown'])
  const boxes = () => Object.fromEntries([...el.querySelectorAll('.builtin-sets input')].map((i) => [i.value, i.checked]))
  assert.deepEqual(boxes(), { quote: true, code: true, image: true, cta: true })

  await press(el.querySelector('.add-section'))
  input(window, el.querySelector('.section-editor [name=display]'), 'Video')
  await press(el.querySelector('.icon-picker [title=Video]'))
  await submit('.section-editor form')
  assert.match(card('video').querySelector('.set-starter textarea').value, /<section class="video">/)
  assert.equal(card('shown').querySelector('.set-starter'), null)
  assert.equal(card('callout').querySelector('.set-starter'), null)
  await press(card('video').querySelector('[title="Move set up"]'))
  assert.deepEqual(names(), ['callout', 'video', 'shown'])
  assert.equal(card('callout').querySelector('[title="Move set up"]'), null)

  // Removing a set with a built-in name must not bring the built-in one back.
  await press(card('callout').querySelector('[title="Remove set"]'))
  const confirm = [...window.document.querySelectorAll('dialog[open] button')].find((b) => /Remove set/.test(b.textContent))
  confirm.form?.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }))
  await settle()
  assert.deepEqual(names(), ['video', 'shown'])
  assert.equal(boxes().callout, false)
  const quote = el.querySelector('.builtin-sets input[value=quote]')
  quote.checked = false
  quote.dispatchEvent(new window.Event('change'))
  await settle()
  await submit('#definition')
  const field = sent.tabs.main.sections[0].fields[0].field
  assert.deepEqual(field.builtin_sets, ['code', 'image', 'cta'])
  assert.equal(field.sets.video.icon, 'Video')
  assert.ok(field.sets.video.order < field.sets.shown.order)

  // The editor offers them in that order, and still shows a set that is turned off.
  const page = new JSDOM(
    `<form><div class="bard"><textarea name="content">[{"type":"set","attrs":{"id":"1","enabled":true,"values":{"type":"quote","quote":"Old"}}}]</textarea></div></form>`,
    { runScripts: 'outside-only', pretendToBeVisual: true, url: 'https://test.local' },
  ).window
  t.after(() => page.close())
  const bard = page.document.querySelector('.bard')
  // The database gives the keys back by name.
  bard.dataset.sets = JSON.stringify({ shown: field.sets.shown, video: field.sets.video })
  bard.dataset.config = JSON.stringify({ builtin_sets: field.builtin_sets })
  page.eval(bundle)
  assert.equal(page.document.querySelector('.set-card textarea').value, 'Old')
  page.document.querySelector('.add-block').click()
  await settle()
  const offered = [...page.document.querySelectorAll('.slash-menu [role=option] b')].map((b) => b.textContent)
  assert.deepEqual(offered.slice(offered.indexOf('Video')), ['Video', 'Shown', 'Code snippet', 'Figure', 'Call to action'])
})

test('shared sets can be chosen, and a set of a field can be shared', async (t) => {
  const { window } = new JSDOM(
    `<cms-blueprint-builder kind="Blueprint" action="/cp/blueprints"></cms-blueprint-builder>`,
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  addBrowserFeatures(window)
  const sent = []
  window.fetch = async (_, { body }) => {
    sent.push({ kind: body.get('kind'), handle: body.get('handle'), data: JSON.parse(body.get('data_json')) })
    return { ok: body.get('kind') === 'Set', url: '' }
  }
  const text = (handle, display) => ({ handle, field: { type: 'text', display } })
  const shared = (handle, Title, ...fields) => ({ ID: 5, Kind: 'Set', Namespace: '', Handle: handle, Title, Data: { display: Title, fields } })
  const el = window.document.querySelector('cms-blueprint-builder')
  el.setAttribute(
    'catalog',
    JSON.stringify([
      {
        ID: 1, Kind: 'Blueprint', Namespace: 'collections.a', Handle: 'a', Title: 'A',
        Data: { fields: [{ handle: 'text', field: { type: 'bard', sets: { own: { display: 'Own', order: 1, fields: [text('x', 'X')] }, gone: { shared: true, order: 2 } } } }] },
      },
      shared('film', 'Film', text('address', 'Address')),
      shared('map', 'Map'),
    ]),
  )
  window.eval(bundle)
  await tick()
  const settle = async () => {
    await tick()
    await tick()
  }
  const press = async (node) => {
    node.click()
    await settle()
  }
  const submit = async (form) => {
    form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }))
    await settle()
  }
  const card = (handle) => [...el.querySelectorAll('.builder-section')].find((c) => c.querySelector('h2 code').textContent === handle)
  await press(el.querySelector('.catalog-row'))
  await press(el.querySelector('.inside-pill'))
  assert.match(card('gone').textContent, /no longer exists/)

  await press(el.querySelector('.use-shared'))
  const picker = el.querySelector('.shared-picker')
  input(window, picker.querySelector('[type=search]'), 'fil')
  await settle()
  assert.deepEqual([...picker.querySelectorAll('[type=checkbox]')].map((i) => i.value), ['film'])
  const box = picker.querySelector('[type=checkbox]')
  box.checked = true
  box.dispatchEvent(new window.Event('change'))
  await settle()
  await submit(picker.querySelector('form'))
  assert.match(card('film').textContent, /Film[\s\S]*Shared[\s\S]*Address/)
  // Its fields are changed in the library, not here.
  assert.equal(card('film').querySelector('.field-tile'), null)
  assert.equal(card('film').querySelector('[title="Edit shared set"]').getAttribute('href'), '/cp/blueprints?kind=set&edit=%2Ffilm')

  await press([...card('own').querySelectorAll('.builder-tools button')].at(-1))
  await submit([...window.document.querySelectorAll('dialog[open] form')].at(-1))
  assert.deepEqual(sent, [{ kind: 'Set', handle: 'own', data: { display: 'Own', fields: [text('x', 'X')] } }])
  assert.match(card('own').textContent, /Shared/)
  await submit(el.querySelector('#definition'))
  assert.deepEqual(sent[1].data.tabs.main.sections[0].fields[0].field.sets, {
    own: { shared: true, order: 1 },
    gone: { shared: true, order: 2 },
    film: { shared: true, order: 3 },
  })
})

function panelPage(name, body = '') {
  return `<title>${name}</title><body data-cp="/admin">
    <div class="cp-frame"><aside id="navigation"><nav>
      <a href="/admin/one">One</a><a href="/admin/two">Two</a>
      <span aria-current="page">${name}</span>
    </nav></aside><main tabindex="-1">${body}</main></div></body>`
}

function openPanel(t, content = '') {
  const { window } = new JSDOM(panelPage('start', content), {
    runScripts: 'outside-only',
    url: 'https://test.local/admin',
    pretendToBeVisual: true,
  })
  t.after(() => window.close())
  addBrowserFeatures(window)
  window.eval(bundle)
  return window
}

const htmlPage = (html) =>
  new Response(html, {
    headers: { 'Content-Type': 'text/html; charset=utf-8' },
  })

test('panel visits preserve the shell and mount editors and dialogs across history', async (t) => {
  const window = openPanel(t)
  const doc = window.document
  const sidebar = doc.querySelector('aside')
  const nav = sidebar.querySelector('nav')
  nav.scrollTop = 54
  window.fetch = async (url) =>
    htmlPage(
      url.endsWith('/one')
        ? panelPage(
            'one',
            `
      <div x-data="{label:'Ready'}"><span x-text="label"></span></div>
      <div class="bard" data-sets="{}" x-ignore><textarea>[]</textarea></div>
      <dialog data-open></dialog>`,
          )
        : panelPage('start'),
    )
  const navigated = () =>
    new Promise((resolve) =>
      doc.addEventListener('cms-navigated', resolve, { once: true }),
    )
  let ready = navigated()
  nav.querySelector('a').click()
  await ready
  await tick()
  assert.equal(doc.title, 'one')
  assert.equal(doc.querySelector('main span').textContent, 'Ready')
  assert.equal(doc.querySelector('dialog').open, true)
  assert.equal(nav.querySelector('[aria-current]').textContent, 'one')
  assert.equal(nav.scrollTop, 54)
  const editor = doc.querySelector('.ProseMirror').editor
  assert.equal(editor.isDestroyed, false)
  ready = navigated()
  window.history.back()
  await ready
  assert.equal(editor.isDestroyed, true)
  assert.equal(doc.title, 'start')
  ready = navigated()
  window.history.forward()
  await ready
  assert.equal(doc.querySelector('aside'), sidebar)
  assert.equal(doc.querySelectorAll('.ProseMirror').length, 1)
  assert.equal(window.location.pathname, '/admin/one')
})

test('only the latest panel response can commit a visit', async (t) => {
  const window = openPanel(t)
  const doc = window.document
  const requests = []
  window.fetch = (_, { signal }) =>
    new Promise((resolve) => requests.push({ resolve, signal }))
  const [one, two] = doc.querySelectorAll('nav a')
  one.click()
  two.click()
  assert.equal(requests[0].signal.aborted, true)
  assert.equal(doc.querySelector('main').getAttribute('aria-busy'), 'true')
  requests[1].resolve(htmlPage(panelPage('two')))
  await tick()
  requests[0].resolve(htmlPage(panelPage('one')))
  await tick()
  assert.equal(doc.title, 'two')
  assert.equal(window.history.length, 2)
  assert.equal(doc.querySelector('main').hasAttribute('aria-busy'), false)
})

test('panel navigation leaves native links alone and respects unsaved changes', async (t) => {
  const window = openPanel(t)
  const doc = window.document
  const link = doc.querySelector('a')
  for (const html of [
    'href="/admin-other"',
    'href="/admin" download',
    'href="/admin" target="_blank"',
    'href="#anchor"',
    'href="/admin" data-cp-reload',
  ]) {
    doc.querySelector('main').innerHTML = `<a ${html}>Native</a>`
    let intercepted
    window.addEventListener(
      'click',
      (event) => {
        intercepted = event.defaultPrevented
        event.preventDefault()
      },
      { once: true },
    )
    doc.querySelector('main a').click()
    assert.equal(intercepted, false, html)
  }
  doc.querySelector('main').innerHTML = '<form data-dirty="true"></form>'
  let requests = 0
  window.fetch = async () => {
    requests++
    return htmlPage(panelPage('one'))
  }
  link.click()
  doc.querySelector('dialog footer button').click()
  await tick()
  assert.equal(requests, 0)
  link.click()
  doc.querySelector('dialog footer [type=submit]').click()
  await tick()
  assert.equal(requests, 1)
  assert.equal(doc.title, 'one')
})

const entryForm = `<form class="entry-form" data-cp-async method="post" action="/admin/entries/9"
  x-data="publish" data-tab="0" :data-dirty="String(dirty)" @input="changed()">
  <input name="_token" value="csrf">
  <div class="publish-field"><input id="f-title" name="field[title]" value="New title"></div>
  <button type="submit" data-cp-save name="intent" value="working">Save working copy</button>
  <button type="submit" name="intent" value="apply">Publish</button>
</form>`

test('keyboard saves include the working-copy intent and follow the redirected URL once', async (t) => {
  const window = openPanel(t, entryForm)
  const doc = window.document
  const requests = []
  window.fetch = (url, options) =>
    new Promise((resolve) => {
      requests.push({ url, options, resolve })
    })
  const shortcut = () =>
    doc.dispatchEvent(
      new window.KeyboardEvent('keydown', {
        key: 's',
        metaKey: true,
        cancelable: true,
      }),
    )
  const sidebar = doc.querySelector('aside')
  const dialog = doc.createElement('dialog')
  doc.body.append(dialog)
  dialog.showModal()
  shortcut()
  assert.equal(requests.length, 0)
  dialog.close()
  shortcut()
  shortcut()
  doc.querySelector('form').requestSubmit()
  assert.equal(requests.length, 1)
  const { url, options, resolve } = requests[0]
  assert.equal(url, 'https://test.local/admin/entries/9')
  assert.equal(options.method, 'POST')
  assert.deepEqual(Object.fromEntries(options.body), {
    _token: 'csrf',
    'field[title]': 'New title',
    intent: 'working',
  })
  const response = htmlPage(
    panelPage(
      'saved',
      '<div class="cp-page"><div class="notice success">Working copy saved.</div></div>',
    ),
  )
  Object.defineProperties(response, {
    redirected: { value: true },
    url: { value: url + '?revision=4' },
  })
  resolve(response)
  await tick()
  assert.equal(window.location.search, '?revision=4')
  assert.equal(doc.querySelector('aside'), sidebar)
  assert.equal(doc.querySelector('main .notice'), null)
  assert.match(doc.querySelector('.cp-toast').textContent, /Working copy saved/)
  doc.querySelector('.cp-toast button').click()
  assert.equal(doc.querySelector('.cp-toast'), null)
})

test('validation keeps the current editor, reports field errors and avoids POST history', async (t) => {
  const window = openPanel(t, entryForm)
  const doc = window.document
  const input = doc.querySelector('#f-title')
  input.value = 'Rejected'
  input.dispatchEvent(new window.Event('input', { bubbles: true }))
  let intent
  window.fetch = async (_, { body }) => {
    intent = body.get('intent')
    return new Response(
      panelPage(
        'rejected',
        `<form class="entry-form" data-tab="1">
      <div class="notice failure"><div data-error-for="title">Pick another title.</div></div>
    </form>`,
      ),
      { status: 422, headers: { 'Content-Type': 'text/html' } },
    )
  }
  doc.querySelector('button[value=apply]').click()
  await tick()
  assert.equal(intent, 'apply')
  assert.equal(doc.querySelector('#f-title'), input)
  assert.equal(input.value, 'Rejected')
  assert.equal(
    doc.querySelector('.field-error').textContent,
    'Pick another title.',
  )
  assert.equal(doc.querySelector('form').dataset.dirty, 'true')
  assert.equal(doc.querySelector('main').inert, false)
  assert.equal(window.location.pathname, '/admin')
  assert.equal(window.history.length, 1)
})

test('failed saves never replay a POST or discard edits', async (t) => {
  const window = openPanel(t, entryForm)
  const doc = window.document
  const input = doc.querySelector('#f-title')
  input.dispatchEvent(new window.Event('input', { bubbles: true }))
  let posts = 0
  window.fetch = async () => {
    posts++
    if (posts === 1) throw Error('offline')
    return new Response('', { status: 419 })
  }
  doc.querySelector('[data-cp-save]').click()
  await tick()
  assert.equal(posts, 1)
  assert.match(
    doc.querySelector('[role=alert]').textContent,
    /could not confirm/i,
  )
  doc.querySelector('[data-cp-save]').click()
  await tick()
  assert.equal(posts, 2)
  assert.match(
    doc.querySelector('[role=alert]').textContent,
    /session expired/i,
  )
  assert.equal(doc.querySelector('#f-title'), input)
  assert.equal(doc.querySelector('form').dataset.dirty, 'true')
  assert.equal(doc.querySelector('.cp-toast'), null)
})

test('a listing prefetch is consumed once, while other routes stay native until clicked', async (t) => {
  const window = openPanel(t)
  const doc = window.document
  const link = doc.querySelector('nav a')
  const requests = []
  window.fetch = async (url, options) => {
    requests.push([url, options.headers.Purpose])
    return htmlPage(panelPage('blog'))
  }
  const hover = (path) => {
    link.href = '/admin/' + path
    link.dispatchEvent(
      new window.PointerEvent('pointerover', {
        bubbles: true,
        pointerType: 'mouse',
      }),
    )
  }
  for (const path of [
    'users',
    'forms',
    'collections/blog/create',
    'collections/blog?settings=1',
  ]) {
    hover(path)
    await new Promise((resolve) => setTimeout(resolve, 130))
  }
  assert.equal(requests.length, 0)
  hover('collections/blog')
  await new Promise((resolve) => setTimeout(resolve, 140))
  assert.deepEqual(requests, [
    ['https://test.local/admin/collections/blog', 'prefetch'],
  ])
  assert.equal(doc.title, 'start')
  link.click()
  await tick()
  assert.equal(doc.title, 'blog')
  assert.equal(requests.length, 1)
})

test('speculative requests never replace an actual visit on failure or after edits', async (t) => {
  for (const edit of [true, false]) {
    const window = openPanel(t)
    const doc = window.document
    const link = doc.querySelector('nav a')
    link.href = '/admin/collections'
    let attempts = 0
    window.fetch = async () => {
      if (++attempts === 1) {
        if (!edit) throw Error('prefetch failed')
        return htmlPage(panelPage('stale'))
      }
      return htmlPage(panelPage('fresh'))
    }
    link.focus()
    await new Promise((resolve) => setTimeout(resolve, 140))
    if (edit) doc.dispatchEvent(new window.Event('input'))
    link.click()
    await tick()
    assert.equal(doc.title, 'fresh')
    assert.equal(attempts, 2)
  }
})

test('history restores list filters, scroll and the editor tab without storing drafts', async (t) => {
  const list = `<div class="filter-bar" x-data="{q:'',status:''}">
    <input type="search" x-model="q">
    <select x-model="status"><option value="">All</option><option value="draft">Draft</option></select>
    <span x-text="q + status"></span></div>`
  const window = openPanel(t, list)
  const doc = window.document
  const main = doc.querySelector('main')
  const frame = () =>
    new Promise((resolve) => window.requestAnimationFrame(resolve))
  const visit = async (go) => {
    const done = new Promise((resolve) =>
      doc.addEventListener('cms-navigated', resolve, { once: true }),
    )
    go()
    await done
    await frame()
  }
  window.fetch = async (url) =>
    htmlPage(
      url.endsWith('/one')
        ? panelPage(
            'edit',
            '<form class="entry-form" data-tab="0"><input value="original"><details class="panel"></details></form>',
          )
        : panelPage('list', list),
    )
  main.querySelector('input').value = 'news'
  main.querySelector('select').value = 'draft'
  main.scrollTop = 320
  await visit(() => doc.querySelector('nav a').click())
  main.querySelector('form').dataset.currentTab = '-1'
  main.querySelector('details').open = true
  main.querySelector('input').value = 'unsaved'
  await visit(() => window.history.back())
  assert.equal(main.querySelector('span').textContent, 'newsdraft')
  assert.equal(main.scrollTop, 320)
  await visit(() => window.history.forward())
  assert.equal(main.querySelector('form').dataset.tab, '-1')
  assert.equal(main.querySelector('details').open, true)
  assert.equal(main.querySelector('input').value, 'original')
})

test('collection reordering moves branches and enforces depth without menu editing controls', async (t) => {
  const window = openPanel(t, `<input name="_token" value="csrf">
    <cms-navigation-editor collection editable expect-root site="fr" handle="pages" max-depth="2"
      items='[{"entry":"a"},{"entry":"b"},{"entry":"c"}]'
      entries='[{"id":"a","title":"Home"},{"id":"b","title":"Team"},{"id":"c","title":"Contact"}]'>
    </cms-navigation-editor>`)
  const editor = window.document.querySelector('cms-navigation-editor')
  await editor.updateComplete
  assert.equal(editor.querySelector('.pill').textContent, 'Root')
  assert.equal(editor.querySelector('[title=Remove],.builder-tools,.entry-picker'), null)
  const move = async (index, key) => {
    editor.querySelectorAll('.grip')[index].dispatchEvent(
      new window.KeyboardEvent('keydown', { key, bubbles: true }),
    )
    await editor.updateComplete
  }
  const levels = () => [...editor.querySelectorAll('.menu-row')].map(row =>
    row.style.getPropertyValue('--depth') + row.querySelector('.field-title span').textContent,
  )
  await move(1, 'ArrowRight')
  await move(0, 'ArrowDown')
  assert.deepEqual(levels(), ['0Contact','0Home','1Team'])
  await move(1, 'ArrowRight')
  assert.deepEqual(levels(), ['0Contact','0Home','1Team'])
  let sent
  window.fetch = async (url, {body}) => {
    sent = [url, JSON.parse(body)]
    return {ok:false,status:422,json:async()=>({message:'Reload the list.'})}
  }
  editor.querySelector('.save-menu').click()
  await tick()
  assert.equal(sent[0], '/admin/collections/pages/order')
  assert.equal(sent[1].site, 'fr')
  assert.equal(sent[1].items[1].children[0].entry, 'b')
  assert.equal(editor.dataset.dirty,'true')
  assert.equal(editor.querySelector('[role=alert]').textContent, 'Reload the list.')
  await move(2, 'ArrowLeft')
  editor.maxDepth = 1
  await editor.updateComplete
  await move(1, 'ArrowRight')
  assert.deepEqual(levels(), ['0Contact','0Home','0Team'])
  assert.equal(editor.querySelector('[title="Move in"]'),null)
})

test('the editor shows a smaller image, and keeps the reference when it is copied', async (t) => {
  const photo = {
    ref: 'media::a.jpg', name: 'a.jpg', image: true, mime: 'image/jpeg', size: 1,
    url: '/full.jpg', thumb: '/thumb.webp', preview: '/preview.webp',
  }
  const { window } = new JSDOM(
    `<form data-library='${JSON.stringify({ [photo.ref]: photo })}'>
      <div class="bard" data-sets="{}" x-ignore><textarea name="content">[{"type":"image","attrs":{"src":"asset::media::a.jpg","alt":"A"}}]</textarea></div>
      <cms-asset-field name="one" value='"media::a.jpg"'></cms-asset-field>
    </form>`,
    { runScripts: 'outside-only', pretendToBeVisual: true, url: 'https://test.local' },
  )
  t.after(() => window.close())
  window.eval(bundle)
  await tick()
  const doc = window.document
  assert.equal(doc.querySelector('cms-asset-field img').getAttribute('src'), '/thumb.webp')
  const image = doc.querySelector('.bard-editable img')
  assert.equal(image.getAttribute('src'), '/preview.webp')
  const { editor } = doc.querySelector('.bard-editable')
  editor.commands.setContent(editor.getHTML())
  const stored = JSON.parse(new window.FormData(doc.querySelector('form')).get('content'))
  assert.equal(stored.find((n) => n.type === 'image').attrs.src, 'asset::media::a.jpg')
  assert.equal(JSON.stringify(stored).includes('preview'), false)
})

test('choosing who can see something keeps an unfinished choice closed', async (t) => {
  const { window } = new JSDOM(
    `<form><cms-access-field name="view[access]" value="group:old" inherits="Members only"
      choices='[{"handle":"staff","title":"Staff"},{"handle":"group:gold","title":"Gold"}]'></cms-access-field></form>`,
    { runScripts: 'outside-only', pretendToBeVisual: true, url: 'https://test.local' },
  )
  t.after(() => window.close())
  window.eval(bundle)
  await tick()
  const doc = window.document
  const value = () => new window.FormData(doc.querySelector('form')).get('view[access]')
  const select = doc.querySelector('select')
  const mode = async (to) => {
    select.value = to
    select.dispatchEvent(new window.Event('change', { bubbles: true }))
    await tick()
  }
  const spaced = doc.createElement('cms-access-field')
  spaced.choices = [{ handle: 'group:gold', title: 'Gold' }]
  spaced.value = ' group:gold, group:gold'
  doc.body.append(spaced)
  await tick()
  assert.equal(spaced.querySelectorAll('.check-list label').length, 1)
  assert.ok(spaced.querySelector('.check-list input').checked)
  spaced.remove()
  const box = (title) =>
    [...doc.querySelectorAll('.check-list label')].find((l) => l.textContent.includes(title)).querySelector('input')
  assert.equal(select.value, 'some')
  assert.ok(box('old (no longer exists)').checked)
  box('Gold').click()
  box('Staff').click()
  await tick()
  assert.equal(value(), 'group:old,group:gold,staff')
  box('old').click()
  box('Gold').click()
  box('Staff').click()
  await tick()
  assert.equal(value(), ',')
  assert.equal(doc.querySelector('form').checkValidity(), false)
  await mode('public')
  assert.equal(value(), 'public')
  assert.equal(doc.querySelector('.check-list'), null)
  await mode('')
  assert.equal(value(), '')
  assert.ok(doc.querySelector('form').checkValidity())
  assert.match(doc.querySelector('cms-access-field').textContent, /Members only/)
})

test('SEO tab previews unsaved changes and keeps the revision', async (t) => {
  const { window } = new JSDOM(
    `<form x-data="publish" data-preview="/cp/preview?revision=1" data-tab="0" @input="changed()">
      <input name="extension[seo][title]" value="My draft">
      <button type="button" @click="tab=-3" data-component="seo" data-index="-3">SEO</button>
      <div x-data="seoPreview"><strong x-text="snippet.title"></strong></div>
    </form>`,
    { runScripts: 'outside-only', url: 'https://test.local' },
  )
  t.after(() => window.close())
  const requests = []
  window.fetch = async (url, opts) => {
    requests.push(String(url))
    return { ok: true, json: async () => ({ title: opts.body.get('extension[seo][title]') + ' · Site' }) }
  }
  window.eval(bundle)
  const doc = window.document
  doc.querySelector('button').click()
  await new Promise((resolve) => setTimeout(resolve, 25))
  assert.deepEqual(requests, ['https://test.local/cp/preview?revision=1&component=seo'])
  assert.equal(doc.querySelector('strong').textContent, 'My draft · Site')
  const input = doc.querySelector('input')
  input.value = 'Edited'
  input.dispatchEvent(new window.Event('input', { bubbles: true }))
  await new Promise((resolve) => setTimeout(resolve, 450))
  assert.equal(doc.querySelector('strong').textContent, 'Edited · Site')
})

test('finder matches navigation, escapes content, and ignores responses after closing', async (t) => {
  const layout = fs.readFileSync(new URL('../views/cp/layout.html', import.meta.url), 'utf8')
  const dialog = layout.slice(layout.indexOf('<dialog id="cp-search"'), layout.indexOf('</dialog>') + 9)
  const { window } = new JSDOM('<body data-cp="/cp"><nav id="navigation"><a href="/cp/blog">Blog</a><a href="/cp/pages">Pages</a></nav>' + dialog, {
    runScripts: 'outside-only', pretendToBeVisual: true, url: 'https://test.local',
  })
  t.after(() => window.close())
  addBrowserFeatures(window)
  const waiting = []
  window.fetch = (path) => new Promise(resolve => waiting.push({ path, resolve }))
  window.eval(bundle)
  await tick()
  const doc = window.document
  const result = () => doc.querySelector('.results a')?.textContent
  assert.match(result(), /Blog/)
  doc.querySelector('dialog').showModal()
  const links = doc.querySelectorAll('.results a')
  window.HTMLElement.prototype.scrollIntoView = () => {}
  links[0].focus()
  links[0].dispatchEvent(new window.KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
  await tick()
  assert.ok(doc.activeElement === links[1], 'focus follows the active result')
  assert.ok(links[1].classList.contains('chosen'))
  doc.querySelector('input').focus()
  const type = value => input(window, doc.querySelector('input'), value)
  type('fish')
  await new Promise(resolve => setTimeout(resolve, 220))
  assert.equal(waiting[0].path, '/cp/finder?q=fish')
  const reply = { ok: true, json: async () => [{ name: '<b>Fish</b>', href: '/cp/fish', detail: 'Pages' }] }
  waiting[0].resolve(reply)
  await tick()
  assert.match(result(), /<b>Fish/)
  assert.equal(doc.querySelector('.results b'), null)
  type('fishy')
  await new Promise(resolve => setTimeout(resolve, 220))
  doc.querySelector('dialog').close()
  waiting[1].resolve(reply)
  await tick()
  assert.match(result(), /Blog/)
})
