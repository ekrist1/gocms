import './panel.js'
import { ask } from './dialog.js'
import globals from './globals.js'
import Alpine from 'alpinejs'
import builder from './builder.js'
import { Editor, Node } from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import { AssetImage, chooseImage } from './images.js'

Alpine.data('builder', builder)
Alpine.data('globals', globals)
Alpine.data('choices', () => ({
  options: {},
  value: null,
  init() {
    const { options, value, multiple } = this.$el.dataset
    this.options = JSON.parse(options)
    const v = JSON.parse(value)
    const list = Array.isArray(v) ? v : v == null || v === '' ? [] : [v]
    for (const id of list)
      if (!Object.hasOwn(this.options, id)) this.options[id] = id
    this.value = multiple === 'true' ? list : (list[0] ?? '')
  },
}))
Alpine.data('publish', () => ({
  dirty: false,
  published: false,
  live: false,
  small: false,
  status: '',
  tab: 0,
  version: 0,
  init() {
    this.tab = Number(this.$el.dataset.tab)
    this.published = this.$el.dataset.published === 'true'
    this.$el.addEventListener('cms-theme', () => {
      if (this.live) this.refresh()
    })
  },
  changed() {
    this.dirty = true
    clearTimeout(this.timer)
    if (this.live) this.timer = setTimeout(() => this.refresh(), 400)
  },
  async refresh() {
    const version = ++this.version
    const form = this.$root
    this.status = 'Refreshing…'
    try {
      const response = await fetch(form.dataset.preview, {
        method: 'POST',
        body: new URLSearchParams(new FormData(form)),
        headers: { 'X-Requested-With': 'XMLHttpRequest', Accept: 'text/html' },
        redirect: 'error',
      })
      if (!response.ok)
        throw Error(
          response.status === 419
            ? 'Session expired. Sign in again.'
            : 'Preview failed (HTTP ' +
                response.status +
                '). Check the field values.',
        )
      const html = await response.text()
      if (version !== this.version) return
      const theme = document.documentElement.dataset.theme
      this.$refs.page.srcdoc = ['dark', 'light'].includes(theme)
        ? html.replace(/<html\b/i, '<html data-theme="' + theme + '"')
        : html
      this.status = 'Preview · unsaved'
    } catch (error) {
      if (version === this.version)
        this.status =
          error.message || 'Preview unavailable. Check field values and access.'
    }
  },
}))
window.Alpine = Alpine
Alpine.start()

function element(parent, tag, text, cls) {
  const el = document.createElement(tag)
  if (text) el.textContent = text
  if (cls) el.className = cls
  parent.append(el)
  return el
}
function button(parent, label, title, action) {
  const btn = element(parent, 'button', label)
  btn.type = 'button'
  btn.title = title
  btn.onmousedown = (e) => e.preventDefault()
  btn.onclick = action
  return btn
}
const defaults = {
  callout: ['tone', 'heading', 'body'],
  quote: ['quote', 'author'],
  code: ['language', 'code'],
  image: ['image', 'alt', 'caption'],
  cta: ['heading', 'text', 'label', 'url'],
}
function setDefinitions(config) {
  const sets = Object.fromEntries(
    Object.entries(defaults).map(([key, fields]) => [
      key,
      { display: key, fields: fields.map((handle) => ({ handle })) },
    ]),
  )
  for (const [key, def] of Object.entries(config)) {
    if (def.sets) Object.assign(sets, def.sets)
    else sets[key] = def
  }
  return sets
}

function setNode(sets) {
  return Node.create({
    name: 'set',
    group: 'block',
    atom: true,
    draggable: true,
    addAttributes() {
      return {
        id: { default: null },
        enabled: { default: true },
        values: { default: {} },
      }
    },
    renderHTML({ node }) {
      return [
        'div',
        { 'data-set': node.attrs.values.type },
        String(node.attrs.values.type),
      ]
    },
    addNodeView() {
      return ({ node, view, getPos }) => {
        function updateAttributes(attrs) {
          const pos = getPos()
          if (pos !== undefined)
            view.dispatch(
              view.state.tr.setNodeMarkup(pos, undefined, {
                ...node.attrs,
                ...attrs,
              }),
            )
        }
        function deleteNode() {
          const pos = getPos()
          if (pos !== undefined)
            view.dispatch(view.state.tr.delete(pos, pos + node.nodeSize))
        }
        const dom = document.createElement('div')
        dom.contentEditable = 'false'
        dom.className = 'set-card'
        const { values } = node.attrs
        const def = sets[values.type]
        const bar = element(dom, 'div', null, 'set-bar')
        element(bar, 'strong', def?.display || values.type)
        const fields = element(dom, 'div')
        button(bar, 'Collapse', 'Toggle fields', (e) => {
          fields.hidden = !fields.hidden
          e.currentTarget.textContent = fields.hidden ? 'Expand' : 'Collapse'
        })
        button(
          bar,
          node.attrs.enabled ? 'Disable' : 'Enable',
          'Toggle visibility',
          () => updateAttributes({ enabled: !node.attrs.enabled }),
        )
        button(bar, '×', 'Remove set', () => deleteNode())
        const controls = new Map()
        for (const f of def?.fields ||
          Object.keys(values)
            .filter((k) => k !== 'type')
            .map((handle) => ({ handle }))) {
          if (!f.handle || typeof values[f.handle] === 'object') continue
          const label = element(
            fields,
            'label',
            f.field?.display || f.display || f.handle,
          )
          const multiline =
            f.field?.type === 'textarea' ||
            ['body', 'quote', 'code'].includes(f.handle)
          const input = element(
            label,
            multiline ? 'textarea' : 'input',
            null,
            'control',
          )
          if (f.field?.type === 'toggle') input.type = 'checkbox'
          function sync(v) {
            if (input.type === 'checkbox') input.checked = !!v
            else if (input.value !== (v ?? '')) input.value = v ?? ''
          }
          controls.set(f.handle, sync)
          sync(values[f.handle])
          input.oninput = () =>
            updateAttributes({
              values: {
                ...node.attrs.values,
                [f.handle]:
                  input.type === 'checkbox' ? input.checked : input.value,
              },
            })
        }
        return {
          dom,
          stopEvent: (e) => !!e.target.closest('input,textarea,button'),
          ignoreMutation: () => true,
          update(next) {
            if (
              next.type !== node.type ||
              next.attrs.id !== node.attrs.id ||
              next.attrs.enabled !== node.attrs.enabled ||
              next.attrs.values.type !== values.type
            )
              return false
            node = next
            controls.forEach((sync, key) => sync(node.attrs.values[key]))
            return true
          },
        }
      }
    },
  })
}

window.cmsBardEditor = function (root) {
  const source = root.querySelector('textarea')
  const sets = setDefinitions(JSON.parse(root.dataset.sets))
  const bar = element(root, 'div', null, 'bard-bar')
  const canvas = element(root, 'div', null, 'cms-prose')
  const notice = element(root, 'small', null, 'hint')
  let editor, wrapped
  function visual() {
    try {
      const data = JSON.parse(source.value)
      wrapped = data?.type === 'doc'
      const nodes = wrapped ? data.content : data
      if (!Array.isArray(nodes))
        throw Error('Expected a Bard array or document.')
      // ProseMirror disallows empty text nodes.
      const content = nodes.map((n) =>
        n.type === 'paragraph' &&
        n.content?.length === 1 &&
        n.content[0].text === ''
          ? { type: 'paragraph' }
          : n,
      )
      editor = new Editor({
        element: canvas,
        extensions: [
          StarterKit.configure({ link: { openOnClick: false } }),
          AssetImage,
          setNode(sets),
        ],
        content: content.length ? { type: 'doc', content } : '',
        enableContentCheck: true,
        onContentError: ({ error }) => {
          throw error
        },
        editorProps: {
          attributes: {
            class: 'bard-editable',
            role: 'textbox',
            'aria-multiline': 'true',
          },
        },
        onUpdate: ({ editor }) => {
          const doc = editor.getJSON()
          source.value = JSON.stringify(wrapped ? doc : doc.content)
          source.dispatchEvent(new Event('input', { bubbles: true }))
        },
      })
      source.hidden = true
      canvas.hidden = false
      notice.textContent = ''
    } catch (e) {
      source.hidden = false
      canvas.hidden = true
      notice.textContent = 'Source mode · ' + e.message
    }
    for (const el of bar.children)
      if (el !== toggle) el.disabled = !source.hidden
    toggle.textContent = source.hidden ? 'JSON' : 'Visual'
  }
  const marks = []
  function tool(label, cmd, attrs, mark) {
    const btn = button(bar, label, cmd, () =>
      editor.chain().focus()[cmd](attrs).run(),
    )
    if (mark) marks.push([btn, mark, attrs])
  }
  tool('↶', 'undo')
  tool('↷', 'redo')
  tool('¶', 'setParagraph')
  for (const level of [2, 3])
    tool('H' + level, 'toggleHeading', { level }, 'heading')
  for (const [key, label] of Object.entries({
    Bold: 'B',
    Italic: 'I',
    Underline: 'U',
    Strike: 'S',
    Code: '<>',
    BulletList: '• List',
    OrderedList: '1. List',
    Blockquote: 'Quote',
    CodeBlock: 'Code',
  })) {
    tool(label, 'toggle' + key, undefined, key[0].toLowerCase() + key.slice(1))
  }
  button(bar, 'Link', 'Edit link', async () => {
    const href = await ask({
      title: 'Edit link',
      label: 'Link URL',
      description: 'Clear the URL to remove the link.',
      value: editor.getAttributes('link').href || 'https://',
      action: 'Apply link',
      validate: (url) =>
        /^(?:javascript|data|vbscript):/i.test(url)
          ? 'Enter a web address or relative path.'
          : '',
    })
    if (href === null) return
    const c = editor.chain().focus().extendMarkRange('link')
    if (href) c.setLink({ href }).run()
    else c.unsetLink().run()
  })
  tool('—', 'setHorizontalRule')
  button(bar, 'Image', 'Insert image', () => chooseImage(editor))
  const select = element(bar, 'select')
  select.add(new Option('+ Set', ''))
  for (const [key, def] of Object.entries(sets))
    select.add(new Option(def.display || key, key))
  select.onchange = () => {
    if (!select.value) return
    editor
      .chain()
      .focus()
      .insertContent({
        type: 'set',
        attrs: {
          id:
            crypto.randomUUID?.() ||
            'set_' + crypto.getRandomValues(new Uint32Array(2)).join('_'),
          enabled: true,
          values: { type: select.value },
        },
      })
      .run()
    select.value = ''
  }
  const toggle = button(bar, 'JSON', 'Switch editor', () => {
    if (!source.hidden) return visual()
    editor.destroy()
    source.hidden = false
    canvas.hidden = true
    toggle.textContent = 'Visual'
    for (const el of bar.children) if (el !== toggle) el.disabled = true
  })
  visual()
  root.addEventListener('keyup', refresh)
  root.addEventListener('click', refresh)
  function refresh() {
    if (source.hidden)
      for (const [btn, mark, attrs] of marks)
        btn.classList.toggle('chosen', editor.isActive(mark, attrs))
  }
}
document.querySelectorAll('.bard').forEach(window.cmsBardEditor)
