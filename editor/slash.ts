import { Extension, type ChainedCommands, type Editor } from '@tiptap/core'
import Suggestion, { type SuggestionProps } from '@tiptap/suggestion'
import { element, icon, newID } from './dom.ts'
import type { SetDefinition } from './sets.ts'

export interface Block {
  /** Matches Bard's "buttons" setting, or "set:" and the set's handle. */
  key: string
  title: string
  help: string
  icon: string
  /** More words to find it by. */
  words: string
  group: string
  chain?: (chain: ChainedCommands) => ChainedCommands
  /** Runs instead of a command. */
  run?: () => unknown
}
type Row = [
  key: string,
  title: string,
  help: string,
  icon: string,
  words: string,
  chain: Block['chain'],
  run?: Block['run'],
]
declare module '@tiptap/core' {
  interface Storage {
    slashMenu: { opened: boolean }
  }
}

// Blocks that the editor can insert.
export function blocks(
  sets: Record<string, SetDefinition>,
  allowed: (button: string) => boolean,
  insertImage: () => unknown,
) {
  const rows: Row[] = [
    [
      'paragraph',
      'Text',
      'Plain paragraph',
      'Pilcrow',
      'body p',
      (c) => c.setParagraph(),
    ],
    ...([2, 3, 4] as const).map((level): Row => [
      'h' + level,
      'Heading ' + level,
      ['Section title', 'Subsection title', 'Small heading'][level - 2],
      'Heading' + level,
      'title h' + level,
      (c) => c.setHeading({ level }),
    ]),
    [
      'unorderedlist',
      'Bullet list',
      'Unordered items',
      'List',
      'ul unordered',
      (c) => c.toggleBulletList(),
    ],
    [
      'orderedlist',
      'Numbered list',
      'Ordered steps',
      'ListOrdered',
      'ol ordered',
      (c) => c.toggleOrderedList(),
    ],
    [
      'quote',
      'Quote',
      'Quoted paragraph',
      'Quote',
      'blockquote',
      (c) => c.toggleBlockquote(),
    ],
    [
      'codeblock',
      'Code block',
      'Preformatted code',
      'SquareCode',
      'pre',
      (c) => c.toggleCodeBlock(),
    ],
    [
      'image',
      'Image',
      'Choose or upload an image',
      'Image',
      'picture photo asset media',
      undefined,
      insertImage,
    ],
    [
      'table',
      'Table',
      'Rows and columns',
      'Table',
      'grid',
      (c) => c.insertTable({ rows: 3, cols: 3, withHeaderRow: true }),
    ],
    [
      'horizontalrule',
      'Divider',
      'Horizontal line',
      'Minus',
      'hr rule separator',
      (c) => c.setHorizontalRule(),
    ],
  ]
  const list: Block[] = rows
    .filter(([key]) => key === 'paragraph' || allowed(key))
    .map(([key, title, help, iconName, words, chain, run]) => ({
      key,
      title,
      help,
      icon: iconName,
      words,
      chain,
      run,
      group: 'Blocks',
    }))
  for (const [key, def] of Object.entries(sets).filter(([, s]) => s.offered))
    list.push({
      key: 'set:' + key,
      title: def.display,
      help: def.instructions || '',
      icon: def.icon,
      words: key + ' set',
      group: def.group,
      chain: (c) =>
        c.insertContent({
          type: 'set',
          attrs: { id: newID(), enabled: true, values: { type: key } },
        }),
    })
  return list
}

export function search(list: Block[], query: string) {
  const words = query.toLowerCase().trim()
  if (!words) return list
  const rank = (item: Block) => {
    const title = item.title.toLowerCase()
    if (title.startsWith(words)) return 0
    if (title.includes(words)) return 1
    return (item.words + ' ' + item.group).toLowerCase().includes(words) ? 2 : 3
  }
  return list
    .map((item) => [rank(item), item] as const)
    .filter(([n]) => n < 3)
    .sort((a, b) => a[0] - b[0])
    .map(([, item]) => item)
}

let menus = 0
function menu() {
  const el = document.createElement('div')
  el.className = 'slash-menu'
  el.id = 'slash-' + ++menus
  el.setAttribute('role', 'listbox')
  el.setAttribute('aria-label', 'Insert a block')
  let items: Block[] = []
  let command: (item: Block) => void
  let index = 0
  function choose(next: number, scroll = false) {
    index = items.length ? (next + items.length) % items.length : 0
    el.querySelectorAll('[role=option]').forEach((option, i) => {
      option.setAttribute('aria-selected', String(i === index))
      if (i === index && scroll) option.scrollIntoView?.({ block: 'nearest' })
    })
  }
  return {
    el,
    get active() {
      return items.length ? el.id + '-' + index : ''
    },
    show(props: SuggestionProps<Block>) {
      ;({ items, command } = props)
      el.replaceChildren()
      let group: string | undefined
      items.forEach((item, i) => {
        // Search results are ranked, so groups would repeat.
        if (!props.query && item.group !== group)
          element(el, 'h3', (group = item.group))
        const option = element(el, 'div', null, 'slash-item')
        option.id = el.id + '-' + i
        option.setAttribute('role', 'option')
        option.append(icon(item.icon))
        const words = element(option, 'span')
        element(words, 'b', item.title)
        if (item.help) element(words, 'small', item.help)
        option.onmousedown = (e) => e.preventDefault()
        option.onmousemove = () => index !== i && choose(i)
        option.onclick = () => command(item)
      })
      if (!items.length) element(el, 'p', 'No matching blocks', 'hint')
      choose(0, true)
    },
    key(event: KeyboardEvent) {
      if (event.key === 'ArrowDown') choose(index + 1, true)
      else if (event.key === 'ArrowUp') choose(index - 1, true)
      else if (['Enter', 'Tab'].includes(event.key) && items[index])
        command(items[index])
      else return false
      return true
    },
  }
}

export const SlashMenu = Extension.create<
  { list: Block[] },
  { opened: boolean }
>({
  name: 'slashMenu',
  addOptions() {
    return { list: [] }
  },
  addStorage() {
    return { opened: false }
  },
  addProseMirrorPlugins() {
    const { storage, options, editor } = this
    return [
      Suggestion<Block>({
        editor,
        char: '/',
        allow: ({ state, range }) =>
          !state.doc.resolve(range.from).parent.type.spec.code,
        items: ({ query }) => search(options.list, query),
        command({ editor, range, props: item }) {
          const chain = editor.chain().focus().deleteRange(range)
          if (item.chain) return void item.chain(chain).run()
          chain.run()
          item.run?.()
        },
        render() {
          let view: ReturnType<typeof menu>
          let unmount: (() => void) | undefined
          let range: SuggestionProps['range']
          const input = editor.view.dom
          const describe = () =>
            input.setAttribute('aria-activedescendant', view.active)
          return {
            onStart(props) {
              range = props.range
              view = menu()
              view.show(props)
              unmount = props.mount(view.el)
              input.setAttribute('aria-controls', view.el.id)
              describe()
            },
            onUpdate(props) {
              range = props.range
              view.show(props)
              describe()
            },
            onKeyDown({ event }) {
              // The toolbar types the slash, so Escape should take it back.
              if (event.key === 'Escape' && storage.opened)
                editor.commands.deleteRange(range)
              const used = view.key(event)
              if (used && editor.isEditable) describe()
              return used
            },
            onExit() {
              storage.opened = false
              unmount?.()
              input.removeAttribute('aria-activedescendant')
              input.removeAttribute('aria-controls')
            },
          }
        },
      }),
    ]
  },
})

// Opens the menu from a button: on the current empty line, or on a new one.
export function openMenu(editor: Editor) {
  const { $from } = editor.state.selection
  editor.storage.slashMenu.opened = true
  const chain = editor.chain().focus()
  if ($from.parent.type.name === 'paragraph' && !$from.parent.content.size)
    return chain.insertContent('/').run()
  const end = $from.depth ? $from.after(1) : editor.state.selection.to
  return chain
    .insertContentAt(end, {
      type: 'paragraph',
      content: [{ type: 'text', text: '/' }],
    })
    .setTextSelection(end + 2)
    .run()
}
