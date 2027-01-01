import {
  Editor,
  Mark,
  type ChainedCommands,
  type JSONContent,
} from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import { Placeholder } from '@tiptap/extensions'
import { BubbleMenu } from '@tiptap/extension-bubble-menu'
import { FloatingMenu } from '@tiptap/extension-floating-menu'
import { TableKit } from '@tiptap/extension-table'
import TextAlign from '@tiptap/extension-text-align'
import Superscript from '@tiptap/extension-superscript'
import Subscript from '@tiptap/extension-subscript'
import { NodeSelection, type Selection } from '@tiptap/pm/state'
import { upload } from './api.ts'
import { remember } from './asset-data.ts'
import { askForm } from './dialog.ts'
import { message } from './element.ts'
import {
  AssetImage,
  editImage,
  imageNode,
  insertImages,
  replaceImage,
} from './images.ts'
import { button, element } from './dom.ts'
import { problemList, type Problems } from './controls.ts'
import { setDefinitions, placeProblems, setNode } from './sets.ts'
import { SlashMenu, blocks, openMenu } from './slash.ts'

const Small = Mark.create({
  name: 'small',
  parseHTML: () => [{ tag: 'small' }],
  renderHTML: () => ['small', 0],
})

interface Tool {
  /** Name in Bard's "buttons" setting. */
  key: string
  icon: string
  label: string
  run: (chain: ChainedCommands) => ChainedCommands
  /** Arguments for isActive. */
  active?: [name: string | object, attributes?: object]
  /** Also shown on selected text. */
  inline?: boolean
}
// Toolbar buttons. null separates groups.
const tools: (Tool | null)[] = [
  ...([2, 3] as const).map((level) => ({
    key: 'h' + level,
    icon: 'Heading' + level,
    label: 'Heading ' + level,
    run: (c: ChainedCommands) => c.toggleHeading({ level }),
    active: ['heading', { level }] as [string, object],
  })),
  null,
  {
    key: 'bold',
    icon: 'Bold',
    label: 'Bold',
    run: (c) => c.toggleBold(),
    active: ['bold'],
    inline: true,
  },
  {
    key: 'italic',
    icon: 'Italic',
    label: 'Italic',
    run: (c) => c.toggleItalic(),
    active: ['italic'],
    inline: true,
  },
  {
    key: 'underline',
    icon: 'Underline',
    label: 'Underline',
    run: (c) => c.toggleUnderline(),
    active: ['underline'],
    inline: true,
  },
  {
    key: 'strikethrough',
    icon: 'Strikethrough',
    label: 'Strikethrough',
    run: (c) => c.toggleStrike(),
    active: ['strike'],
    inline: true,
  },
  {
    key: 'code',
    icon: 'Code',
    label: 'Inline code',
    run: (c) => c.toggleCode(),
    active: ['code'],
    inline: true,
  },
  {
    key: 'superscript',
    icon: 'Superscript',
    label: 'Superscript',
    run: (c) => c.toggleSuperscript(),
    active: ['superscript'],
    inline: true,
  },
  {
    key: 'subscript',
    icon: 'Subscript',
    label: 'Subscript',
    run: (c) => c.toggleSubscript(),
    active: ['subscript'],
    inline: true,
  },
  {
    key: 'removeformat',
    icon: 'RemoveFormatting',
    label: 'Clear formatting',
    run: (c) => c.unsetAllMarks(),
  },
  null,
  {
    key: 'unorderedlist',
    icon: 'List',
    label: 'Bullet list',
    run: (c) => c.toggleBulletList(),
    active: ['bulletList'],
  },
  {
    key: 'orderedlist',
    icon: 'ListOrdered',
    label: 'Numbered list',
    run: (c) => c.toggleOrderedList(),
    active: ['orderedList'],
  },
  {
    key: 'quote',
    icon: 'Quote',
    label: 'Quote',
    run: (c) => c.toggleBlockquote(),
    active: ['blockquote'],
  },
  {
    key: 'codeblock',
    icon: 'SquareCode',
    label: 'Code block',
    run: (c) => c.toggleCodeBlock(),
    active: ['codeBlock'],
  },
  null,
  ...(['left', 'center', 'right'] as const).map((side) => ({
    key: 'align' + side,
    icon: 'Align' + side[0].toUpperCase() + side.slice(1),
    label: 'Align ' + side,
    run: (c: ChainedCommands) => c.setTextAlign(side),
    active: [{ textAlign: side }] as [object],
  })),
  null,
]
// Without a "buttons" setting, show a compact toolbar. The rest stays available
// through the slash menu, selection toolbar and keyboard shortcuts.
const standard =
  'h2 h3 h4 bold italic underline strikethrough code unorderedlist orderedlist quote codeblock anchor image table horizontalrule removeformat'.split(
    ' ',
  )

async function editLink(editor: Editor) {
  const link = editor.getAttributes('link')
  const values = await askForm<{ href: string; blank: boolean }>({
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

interface Config {
  buttons?: string[]
  container?: string
  placeholder?: string
  builtin_sets?: unknown
}

const cleanup = new WeakMap<HTMLElement, () => void>()
export function destroyEditors() {
  for (const root of document.querySelectorAll<HTMLElement>('.bard'))
    cleanup.get(root)?.()
}

/**
 * Starts the editor on its textarea. Returns a function that ends it.
 *
 * @param problems - Messages for fields in sets, by their path in the document
 */
export function bardEditor(root: HTMLElement, problems: Problems = {}) {
  const source = root.querySelector('textarea')!
  const config: Config = JSON.parse(root.dataset.config || '{}') || {}
  const sets = setDefinitions(
    JSON.parse(root.dataset.sets || '{}'),
    config.builtin_sets,
  )
  const names = Array.isArray(config.buttons) ? config.buttons : standard
  const allowed = (name: string) => names.includes(name)
  const assets = { container: config.container || '' }

  const bar = element(root, 'div', null, 'bard-bar')
  bar.setAttribute('role', 'toolbar')
  bar.setAttribute('aria-label', 'Formatting')
  const canvas = element(root, 'div', null, 'cms-prose')
  const foot = element(root, 'div', null, 'bard-foot')
  const notice = element(foot, 'span')
  notice.setAttribute('role', 'status')
  const count = element(foot, 'span')
  // Unset while the document is edited as JSON, when the buttons are disabled.
  let editor: Editor
  let wrapped = false
  // What to update when the selection changes.
  const states: (() => void)[] = []
  const watch = (btn: HTMLElement, ...active: NonNullable<Tool['active']>) =>
    states.push(() => {
      const on = (editor.isActive as (...args: unknown[]) => boolean)(...active)
      btn.classList.toggle('chosen', on)
      btn.setAttribute('aria-pressed', String(on))
    })

  function tool(parent: Element, t: Tool) {
    const run = () => t.run(editor.chain().focus()).run()
    const btn = button(parent, '', t.label, run, t.icon)
    if (t.active) watch(btn, ...t.active)
  }
  const divide = (parent: Element) => element(parent, 'i', null, 'divider')

  async function uploadImages(files: FileList, pos?: number) {
    const images = [...files].filter((f) => f.type.startsWith('image/'))
    if (!images.length) return
    notice.textContent = 'Uploading ' + images.length + ' image(s)…'
    const failed: string[] = []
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
        failed.push(file.name + ': ' + message(e))
      }
    }
    notice.textContent = failed.join(' ')
  }

  function bubble(
    name: string,
    show: (editor: Editor, selection: Selection) => boolean,
    build: (el: HTMLElement) => void,
  ) {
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
    const plain = (editor: Editor, sel: Selection) =>
      !sel.empty &&
      !(sel instanceof NodeSelection) &&
      !editor.isActive('codeBlock')
    const text = bubble('textMenu', plain, (el) => {
      for (const t of tools)
        if (t?.inline && (allowed(t.key) || !config.buttons)) tool(el, t)
      if (allowed('anchor')) {
        divide(el)
        watch(button(el, '', 'Link', () => editLink(editor), 'Link'), 'link')
      }
    })
    const link = bubble(
      'linkMenu',
      (editor, sel) => sel.empty && editor.isActive('link'),
      (el) => {
        const href = element(el, 'a', null, 'bubble-url')
        href.target = '_blank'
        href.rel = 'noopener noreferrer'
        states.push(() => {
          const url: string = editor.getAttributes('link').href || ''
          href.textContent = url
          href.href = /^(https?:|mailto:|tel:|\/|#)/i.test(url) ? url : '#'
        })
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
      (_editor, sel) =>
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
        const act = (label: string, run: Tool['run']) =>
          button(el, label, label, () => run(editor.chain().focus()).run())
        act('+ Row', (c) => c.addRowAfter())
        act('+ Column', (c) => c.addColumnAfter())
        divide(el)
        act('− Row', (c) => c.deleteRow())
        act('− Column', (c) => c.deleteColumn())
        divide(el)
        act('Header row', (c) => c.toggleHeaderRow())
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

  const refresh = () => states.forEach((update) => update())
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
      const unplaced = placeProblems(data, problems)
      if (!Array.isArray(nodes))
        throw Error('Expected a Bard array or document.')
      // ProseMirror disallows empty text nodes.
      const clean = (list: JSONContent[]): JSONContent[] =>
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
              !files ||
              ![...files].some((f) => f.type.startsWith('image/'))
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
            if (!files?.length || event.clipboardData?.getData('text/html'))
              return false
            uploadImages(files)
            return [...files].some((f) => f.type.startsWith('image/'))
          },
        },
        // A new editor already sends these while it is being made.
        onTransaction: ({ editor: changed }) =>
          changed === editor && refresh(),
        onUpdate: ({ editor }) => {
          const doc = editor.getJSON()
          // The editor keeps an empty last line for typing. It isn't content.
          const last = () => doc.content.at(-1)
          while (
            doc.content.length > 1 &&
            last()?.type === 'paragraph' &&
            !last()?.content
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
      problemList(root, unplaced)
      problems = {}
    } catch (e) {
      source.hidden = false
      canvas.hidden = true
      count.textContent = ''
      notice.textContent = 'JSON mode · ' + message(e)
      problemList(root, problems)
      problems = {}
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
    if (t && allowed(t.key)) tool(bar, t)
    else if (!t && bar.lastElementChild?.tagName !== 'I') divide(bar)
  }
  if (allowed('anchor'))
    watch(button(bar, '', 'Link', () => editLink(editor), 'Link'), 'link')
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
      full.firstElementChild?.setAttribute('name', on ? 'Minimize2' : 'Maximize2')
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
  const destroy = () => {
    cleanup.delete(root)
    if (!editor.isDestroyed) editor.destroy()
  }
  cleanup.set(root, destroy)
  return destroy
}
