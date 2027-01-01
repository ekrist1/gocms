import { Editor, Mark } from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import { Placeholder } from '@tiptap/extensions'
import { BubbleMenu } from '@tiptap/extension-bubble-menu'
import { FloatingMenu } from '@tiptap/extension-floating-menu'
import { TableKit } from '@tiptap/extension-table'
import TextAlign from '@tiptap/extension-text-align'
import Superscript from '@tiptap/extension-superscript'
import Subscript from '@tiptap/extension-subscript'
import { NodeSelection } from '@tiptap/pm/state'
import { upload } from './api.js'
import { remember } from './assets.js'
import { askForm } from './dialog.js'
import {
  AssetImage,
  editImage,
  imageNode,
  insertImages,
  replaceImage,
} from './images.js'
import { button, element, setDefinitions, setNode } from './sets.js'
import { SlashMenu, blocks, openMenu } from './slash.js'

const Small = Mark.create({
  name: 'small',
  parseHTML: () => [{ tag: 'small' }],
  renderHTML: () => ['small', 0],
})

// Toolbar buttons: Bard name, icon, label, command, options, active check.
// null separates groups.
const tools = [
  ['h2', 'Heading2', 'Heading 2', 'toggleHeading', { level: 2 }, 'heading'],
  ['h3', 'Heading3', 'Heading 3', 'toggleHeading', { level: 3 }, 'heading'],
  null,
  ['bold', 'Bold', 'Bold', 'toggleBold', , 'bold'],
  ['italic', 'Italic', 'Italic', 'toggleItalic', , 'italic'],
  ['underline', 'Underline', 'Underline', 'toggleUnderline', , 'underline'],
  [
    'strikethrough',
    'Strikethrough',
    'Strikethrough',
    'toggleStrike',
    ,
    'strike',
  ],
  ['code', 'Code', 'Inline code', 'toggleCode', , 'code'],
  [
    'superscript',
    'Superscript',
    'Superscript',
    'toggleSuperscript',
    ,
    'superscript',
  ],
  ['subscript', 'Subscript', 'Subscript', 'toggleSubscript', , 'subscript'],
  ['removeformat', 'RemoveFormatting', 'Clear formatting', 'unsetAllMarks'],
  null,
  ['unorderedlist', 'List', 'Bullet list', 'toggleBulletList', , 'bulletList'],
  [
    'orderedlist',
    'ListOrdered',
    'Numbered list',
    'toggleOrderedList',
    ,
    'orderedList',
  ],
  ['quote', 'Quote', 'Quote', 'toggleBlockquote', , 'blockquote'],
  ['codeblock', 'SquareCode', 'Code block', 'toggleCodeBlock', , 'codeBlock'],
  null,
  [
    'alignleft',
    'AlignLeft',
    'Align left',
    'setTextAlign',
    'left',
    { textAlign: 'left' },
  ],
  [
    'aligncenter',
    'AlignCenter',
    'Align center',
    'setTextAlign',
    'center',
    { textAlign: 'center' },
  ],
  [
    'alignright',
    'AlignRight',
    'Align right',
    'setTextAlign',
    'right',
    { textAlign: 'right' },
  ],
  null,
]
// Without a "buttons" setting, show a compact toolbar. The rest stays available
// through the slash menu, selection toolbar and keyboard shortcuts.
const standard =
  'h2 h3 h4 bold italic underline strikethrough code unorderedlist orderedlist quote codeblock anchor image table horizontalrule removeformat'.split(
    ' ',
  )

async function editLink(editor) {
  const link = editor.getAttributes('link')
  const values = await askForm({
    title: link.href ? 'Edit link' : 'Add link',
    icon: 'Link',
    action: 'Apply link',
    fields: [
      {
        name: 'href',
        label: 'URL',
        value: link.href,
        placeholder: 'https:// or /page',
        help: link.href ? 'Clear the URL to remove the link.' : '',
        validate: (url) =>
          /^\s*(?:javascript|data|vbscript):/i.test(url)
            ? 'Enter a web address or relative path.'
            : '',
      },
      {
        name: 'blank',
        label: 'Open in a new tab',
        toggle: true,
        value: link.target === '_blank',
      },
    ],
  })
  if (!values) return
  const chain = editor.chain().focus().extendMarkRange('link')
  if (!values.href) return chain.unsetLink().run()
  const attrs = { href: values.href, target: values.blank ? '_blank' : null }
  if (editor.state.selection.empty && !link.href)
    chain.insertContent({
      type: 'text',
      text: values.href,
      marks: [{ type: 'link', attrs }],
    })
  else chain.setLink(attrs)
  chain.run()
}

export function bardEditor(root) {
  const source = root.querySelector('textarea')
  const config = JSON.parse(root.dataset.config || '{}') || {}
  const sets = setDefinitions(JSON.parse(root.dataset.sets || '{}'))
  const names = Array.isArray(config.buttons) ? config.buttons : standard
  const allowed = (name) => names.includes(name)
  const assets = { container: config.container || '' }

  const bar = element(root, 'div', null, 'bard-bar')
  bar.setAttribute('role', 'toolbar')
  bar.setAttribute('aria-label', 'Formatting')
  const canvas = element(root, 'div', null, 'cms-prose')
  const foot = element(root, 'div', null, 'bard-foot')
  const notice = element(foot, 'span')
  notice.setAttribute('role', 'status')
  const count = element(foot, 'span')
  let editor, wrapped
  const states = []

  function tool(parent, [, iconName, label, command, options, active]) {
    const btn = button(
      parent,
      '',
      label,
      () => editor.chain().focus()[command](options).run(),
      iconName,
    )
    if (active) {
      const args = typeof active === 'string' ? [active, options] : [active]
      states.push([btn, args])
    }
    return btn
  }
  const divide = (parent) => element(parent, 'i', null, 'divider')

  async function uploadImages(files, pos) {
    const images = [...files].filter((f) => f.type.startsWith('image/'))
    if (!images.length) return false
    notice.textContent = 'Uploading ' + images.length + ' image(s)…'
    const failed = []
    for (const file of images) {
      try {
        const [item] = remember([await upload(file, assets)])
        if (editor.isDestroyed) return
        const chain = editor.chain().focus()
        if (pos === undefined) chain.insertContent(imageNode(item))
        else
          chain.insertContentAt(
            Math.min(pos, editor.state.doc.content.size),
            imageNode(item),
          )
        chain.run()
      } catch (e) {
        failed.push(file.name + ': ' + e.message)
      }
    }
    notice.textContent = failed.join(' ')
  }

  function bubble(name, show, build) {
    const el = element(null, 'div', null, 'bard-bubble')
    el.setAttribute('role', 'toolbar')
    build(el)
    return BubbleMenu.extend({ name }).configure({
      element: el,
      pluginKey: name,
      updateDelay: 50,
      shouldShow: ({ editor, state }) =>
        editor.isEditable &&
        (editor.isFocused || el.contains(document.activeElement)) &&
        show(editor, state.selection),
      options: { placement: 'top', offset: 8, flip: true, shift: true },
    })
  }

  // Builds the contextual toolbars. They are recreated with every visual session.
  function menus() {
    const plain = (editor, sel) =>
      !sel.empty &&
      !(sel instanceof NodeSelection) &&
      !editor.isActive('codeBlock')
    const text = bubble('textMenu', plain, (el) => {
      for (const t of tools)
        if (
          t &&
          /^toggle(Bold|Italic|Underline|Strike|Code|Superscript|Subscript)$/.test(
            t[3],
          ) &&
          (allowed(t[0]) || !config.buttons)
        )
          tool(el, t)
      if (allowed('anchor')) {
        divide(el)
        states.push([
          button(el, '', 'Link', () => editLink(editor), 'Link'),
          ['link'],
        ])
      }
    })
    const link = bubble(
      'linkMenu',
      (editor, sel) => sel.empty && editor.isActive('link'),
      (el) => {
        const href = element(el, 'a', null, 'bubble-url')
        href.target = '_blank'
        href.rel = 'noopener noreferrer'
        states.push([
          {
            classList: {
              toggle() {
                const url = editor.getAttributes('link').href || ''
                href.textContent = url
                href.href = /^(https?:|mailto:|tel:|\/|#)/i.test(url)
                  ? url
                  : '#'
              },
            },
            setAttribute() {},
          },
          ['link'],
        ])
        button(el, '', 'Edit link', () => editLink(editor), 'Pencil')
        button(
          el,
          '',
          'Remove link',
          () =>
            editor.chain().focus().extendMarkRange('link').unsetLink().run(),
          'Unlink',
        )
      },
    )
    const image = bubble(
      'imageMenu',
      (editor, sel) =>
        sel instanceof NodeSelection && sel.node.type.name === 'image',
      (el) => {
        button(
          el,
          '',
          'Alternative text and caption',
          () => editImage(editor),
          'Pencil',
        )
        button(
          el,
          '',
          'Replace image',
          () => replaceImage(editor, assets),
          'Images',
        )
        button(
          el,
          '',
          'Remove image',
          () => editor.chain().focus().deleteSelection().run(),
          'Trash2',
        )
      },
    )
    const table = bubble(
      'tableMenu',
      (editor, sel) =>
        sel.empty && editor.isActive('table') && !editor.isActive('link'),
      (el) => {
        const act = (label, command) =>
          button(el, label, label, () =>
            editor.chain().focus()[command]().run(),
          )
        act('+ Row', 'addRowAfter')
        act('+ Column', 'addColumnAfter')
        divide(el)
        act('− Row', 'deleteRow')
        act('− Column', 'deleteColumn')
        divide(el)
        act('Header row', 'toggleHeaderRow')
        button(
          el,
          '',
          'Delete table',
          () => editor.chain().focus().deleteTable().run(),
          'Trash2',
        )
      },
    )
    const plus = element(null, 'div', null, 'bard-plus')
    button(plus, '', 'Add a block', () => openMenu(editor), 'Plus')
    const floating = FloatingMenu.configure({
      element: plus,
      pluginKey: 'plusMenu',
      options: { placement: 'left', offset: 6, flip: false },
    })
    return [text, link, image, table, floating]
  }

  function refresh() {
    for (const [btn, args] of states) {
      const on = editor.isActive(...args)
      btn.classList.toggle('chosen', on)
      btn.setAttribute('aria-pressed', String(on))
    }
  }
  function tally() {
    // Plain text leaves out sets, which hold their own fields.
    const words =
      editor.getText({ blockSeparator: ' ' }).match(/\S+/g)?.length || 0
    count.textContent = words + (words === 1 ? ' word' : ' words')
  }

  function visual() {
    try {
      const data = JSON.parse(source.value)
      wrapped = data?.type === 'doc'
      const nodes = wrapped ? data.content : data
      if (!Array.isArray(nodes))
        throw Error('Expected a Bard array or document.')
      // ProseMirror disallows empty text nodes.
      const clean = (list) =>
        list
          .filter((n) => n.type !== 'text' || n.text !== '')
          .map((n) => (n.content ? { ...n, content: clean(n.content) } : n))
      const content = clean(nodes)
      editor = new Editor({
        element: canvas,
        extensions: [
          StarterKit.configure({
            link: {
              openOnClick: false,
              HTMLAttributes: { target: null, rel: null, class: null },
            },
          }),
          TextAlign.configure({ types: ['heading', 'paragraph'] }),
          TableKit.configure({ table: { resizable: false } }),
          Superscript,
          Subscript,
          Small,
          AssetImage,
          setNode(sets),
          Placeholder.configure({
            placeholder: ({ node }) =>
              node.type.name === 'heading'
                ? 'Heading'
                : config.placeholder || 'Write, or type / to add a block',
          }),
          SlashMenu.configure({
            list: blocks(sets, allowed, () => insertImages(editor, assets)),
          }),
          ...menus(),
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
            'aria-label': root.dataset.label || 'Rich text',
          },
          handleDrop(view, event, _slice, moved) {
            const files = event.dataTransfer?.files
            if (
              moved ||
              ![...(files || [])].some((f) => f.type.startsWith('image/'))
            )
              return false
            event.preventDefault()
            uploadImages(
              files,
              view.posAtCoords({ left: event.clientX, top: event.clientY })
                ?.pos,
            )
            return true
          },
          handlePaste(_view, event) {
            const files = event.clipboardData?.files
            // Word processors add a picture of the text next to the text itself.
            if (!files?.length || event.clipboardData.getData('text/html'))
              return false
            uploadImages(files)
            return [...files].some((f) => f.type.startsWith('image/'))
          },
        },
        onTransaction: () => editor && refresh(),
        onUpdate: ({ editor }) => {
          const doc = editor.getJSON()
          // The editor keeps an empty last line for typing. It isn't content.
          while (
            doc.content.length > 1 &&
            doc.content.at(-1).type === 'paragraph' &&
            !doc.content.at(-1).content
          )
            doc.content.pop()
          source.value = JSON.stringify(wrapped ? doc : doc.content)
          source.dispatchEvent(new Event('input', { bubbles: true }))
          tally()
        },
      })
      source.hidden = true
      canvas.hidden = false
      notice.textContent = ''
      tally()
      refresh()
    } catch (e) {
      source.hidden = false
      canvas.hidden = true
      count.textContent = ''
      notice.textContent = 'JSON mode · ' + e.message
    }
    sync()
  }
  function sync() {
    for (const el of bar.querySelectorAll('button'))
      if (!el.dataset.always) el.disabled = !source.hidden
    toggle.setAttribute('aria-pressed', String(!source.hidden))
  }

  const add = button(bar, '', 'Add a block', () => openMenu(editor), 'Plus')
  add.className = 'add-block'
  add.append('Add')
  divide(bar)
  for (const t of tools) {
    if (t && allowed(t[0])) tool(bar, t)
    else if (!t && bar.lastChild.tagName !== 'I') divide(bar)
  }
  if (allowed('anchor'))
    states.push([
      button(bar, '', 'Link', () => editLink(editor), 'Link'),
      ['link'],
    ])
  if (allowed('image'))
    button(bar, '', 'Image', () => insertImages(editor, assets), 'Image')
  const right = element(bar, 'span', null, 'bar-end')
  button(right, '', 'Undo', () => editor.chain().focus().undo().run(), 'Undo2')
  button(right, '', 'Redo', () => editor.chain().focus().redo().run(), 'Redo2')
  const toggle = button(
    right,
    '',
    'Edit as JSON',
    () => {
      if (!source.hidden) return visual()
      editor.destroy()
      editor = null
      states.length = permanent
      source.hidden = false
      canvas.hidden = true
      count.textContent = ''
      notice.textContent = 'JSON mode'
      sync()
    },
    'Braces',
  )
  const full = button(
    right,
    '',
    'Full screen',
    () => {
      const on = root.classList.toggle('bard-full')
      full.setAttribute('aria-pressed', String(on))
      full.firstChild.setAttribute('name', on ? 'Minimize2' : 'Maximize2')
    },
    'Maximize2',
  )
  toggle.dataset.always = full.dataset.always = 'true'
  root.addEventListener('keydown', (e) => {
    if (
      e.key !== 'Escape' ||
      e.defaultPrevented ||
      !root.classList.contains('bard-full')
    )
      return
    full.click()
  })
  const permanent = states.length
  visual()
}
