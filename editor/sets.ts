import { Node } from '@tiptap/core'
import type { Node as DocNode } from '@tiptap/pm/model'
import {
  configOf,
  control,
  summary,
  within,
  type Problems,
  type Show,
} from './controls.ts'
import { button, element, icon, newID } from './dom.ts'
import { inOrder, type SetConfig, type SetField } from './fields.ts'
import { setIcon } from './icons.ts'

export interface SetDefinition {
  display: string
  instructions?: string
  icon: string
  fields: SetField[]
  group: string
  /** Whether the menu has it. Others only show in documents that hold them. */
  offered: boolean
}
type Values = Record<string, unknown> & { type: string }

const text = (handle: string, display: string): SetField => ({
  handle,
  field: { type: 'text', display },
})
const area = (handle: string, display: string): SetField => ({
  handle,
  field: { type: 'textarea', display },
})
/** The sets that need no blueprint. They match the HTML in the Go renderer. */
export const builtinSets: Record<string, SetConfig> = {
  callout: {
    display: 'Callout',
    instructions: 'Highlight a tip or warning',
    icon: 'Megaphone',
    fields: [
      {
        handle: 'tone',
        field: {
          type: 'select',
          display: 'Tone',
          options: {
            info: 'Info',
            success: 'Success',
            warning: 'Warning',
            danger: 'Danger',
          },
        },
      },
      text('heading', 'Heading'),
      area('body', 'Body'),
    ],
  },
  quote: {
    display: 'Pull quote',
    instructions: 'A large quote with an author',
    icon: 'Quote',
    fields: [area('quote', 'Quote'), text('author', 'Author')],
  },
  code: {
    display: 'Code snippet',
    instructions: 'Code with a language label',
    icon: 'CodeXml',
    fields: [
      text('language', 'Language'),
      { handle: 'code', field: { type: 'code', display: 'Code' } },
    ],
  },
  image: {
    display: 'Figure',
    instructions: 'A wide image with a caption',
    icon: 'Image',
    fields: [
      {
        handle: 'image',
        field: { type: 'assets', max_items: 1, display: 'Image' },
      },
      text('alt', 'Alternative text'),
      text('caption', 'Caption'),
    ],
  },
  cta: {
    display: 'Call to action',
    instructions: 'A heading, text and button',
    icon: 'MousePointerClick',
    fields: [
      text('heading', 'Heading'),
      text('text', 'Text'),
      text('label', 'Button label'),
      text('url', 'URL'),
    ],
  },
}

// Blueprints list sets directly, or inside groups like { text: { sets: {…} } }.
/**
 * The sets of a rich text field.
 *
 * @param builtin - The built-in sets that the field offers. All, if it isn't a list.
 */
export function setDefinitions(
  config: Record<string, SetConfig>,
  builtin?: unknown,
) {
  const sets: Record<string, SetDefinition> = {}
  const add = (key: string, def: SetConfig, group: string, offered = true) => {
    const base = builtinSets[key]
    const fields = (def.fields || []).map((f) => {
      // Older blueprints describe the fields of the bundled sets with labels only.
      const known = base?.fields?.find((b) => b.handle === f.handle)
      if (typeof known?.field !== 'object' || f.field) return f
      const display = known.field.options ? known.field.display : f.display
      return { ...known, field: { ...known.field, display } }
    })
    sets[key] = {
      display: def.display ?? key,
      instructions: def.instructions ?? base?.instructions,
      icon: setIcon(def.icon, base?.icon),
      fields,
      group,
      offered,
    }
  }
  for (const [key, def] of inOrder(config)) {
    if (def.sets)
      for (const [k, d] of inOrder(def.sets)) add(k, d, def.display || key)
    else add(key, def, 'Sets')
  }
  for (const [key, def] of Object.entries(builtinSets))
    if (!sets[key])
      add(key, def, 'Sets', !Array.isArray(builtin) || builtin.includes(key))
  return sets
}

// Messages for the fields of a set, by its values. They stay with the values when
// the set moves or is drawn again, and come back when an edit is undone.
const messages = new WeakMap<object, Problems>()

/**
 * Gives each set of a document its messages. They come by their path, such as
 * "2.attrs.values.heading". Returns those that belong to no set.
 */
export function placeProblems(doc: unknown, problems: Problems) {
  const rest: Problems = {}
  const split = '.attrs.values.'
  for (const [path, texts] of Object.entries(problems)) {
    const at = path.indexOf(split)
    let node = at < 0 ? undefined : doc
    for (const part of path.slice(0, Math.max(at, 0)).split('.'))
      node = (node as Record<string, unknown> | undefined)?.[part]
    const values = (node as { attrs?: { values?: unknown } } | undefined)?.attrs
      ?.values
    if (values && typeof values === 'object')
      messages.set(values, {
        ...messages.get(values),
        [path.slice(at + split.length)]: texts,
      })
    else rest[path] = texts
  }
  return rest
}
// The messages that still apply once a field has changed.
const others = (problems: Problems, handle: string): Problems =>
  Object.fromEntries(
    Object.entries(problems).filter(
      ([path]) => path !== handle && !path.startsWith(handle + '.'),
    ),
  )

export function setNode(sets: Record<string, SetDefinition>) {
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
        function update(attrs: Record<string, unknown>) {
          const pos = getPos()
          if (pos !== undefined)
            view.dispatch(
              view.state.tr.setNodeMarkup(pos, undefined, {
                ...node.attrs,
                ...attrs,
              }),
            )
        }
        function remove() {
          const pos = getPos()
          if (pos !== undefined)
            view.dispatch(view.state.tr.delete(pos, pos + node.nodeSize))
        }
        function duplicate() {
          const pos = getPos()
          if (pos !== undefined)
            view.dispatch(
              view.state.tr.insert(
                pos + node.nodeSize,
                node.type.create({ ...node.attrs, id: newID() }),
              ),
            )
        }
        function move(direction: number) {
          const pos = getPos()
          if (pos === undefined) return
          const $pos = view.state.doc.resolve(pos)
          const sibling =
            direction < 0
              ? $pos.nodeBefore
              : $pos.parent.maybeChild($pos.index() + 1)
          if (!sibling) return
          const to =
            direction < 0 ? pos - sibling.nodeSize : pos + sibling.nodeSize
          view.dispatch(
            view.state.tr
              .delete(pos, pos + node.nodeSize)
              .insert(to, node)
              .scrollIntoView(),
          )
        }
        const values: Values = node.attrs.values
        const def: SetDefinition | undefined = sets[values.type]
        const dom = document.createElement('div')
        dom.contentEditable = 'false'
        dom.className = 'set-card'
        dom.classList.toggle('disabled', !node.attrs.enabled)
        const bar = element(dom, 'div', null, 'set-bar')
        const grip = icon('GripVertical')
        grip.title = 'Drag to move'
        bar.append(grip, icon(def?.icon || 'Blocks'))
        element(bar, 'strong', def?.display || values.type)
        const digest = element(bar, 'span', null, 'set-summary')
        const fields = element(dom, 'div', null, 'set-fields')
        const list: SetField[] = (
          def?.fields ||
          Object.keys(values)
            .filter((k) => k !== 'type')
            .map((handle) => ({ handle }))
        ).filter((f) => f.handle)
        const collapse = button(
          bar,
          '',
          'Collapse or expand',
          () => {
            fields.hidden = !fields.hidden
            collapse.setAttribute('aria-expanded', String(!fields.hidden))
            digest.textContent = fields.hidden ? summary(list, node.attrs.values) : ''
          },
          'ChevronDown',
        )
        collapse.setAttribute('aria-expanded', 'true')
        button(bar, '', 'Move up', () => move(-1), 'ArrowUp')
        button(bar, '', 'Move down', () => move(1), 'ArrowDown')
        button(bar, '', 'Duplicate set', duplicate, 'Copy')
        button(
          bar,
          '',
          'Toggle visibility',
          () => update({ enabled: !node.attrs.enabled }),
          node.attrs.enabled ? 'Eye' : 'EyeOff',
        )
        button(bar, '', 'Remove set', remove, 'Trash2')

        const controls = new Map<string, Show>()
        const notes = new Map<string, HTMLElement>()
        const problems = () => messages.get(node.attrs.values) ?? {}
        const showProblems = () =>
          notes.forEach((note, handle) => {
            const text = (problems()[handle] ?? []).join(' ')
            if (note.textContent !== text) note.textContent = text
          })
        for (const f of list) {
          const field = configOf(f)
          const name = field.display || f.handle
          const box = element(fields, 'div', null, 'set-field')
          const label = element(box, 'label', name)
          const id = (label.htmlFor = newID())
          controls.set(
            f.handle,
            control(box, {
              handle: f.handle,
              field,
              id,
              label: name,
              value: values[f.handle],
              problems: within(problems(), f.handle),
              change: (v) => {
                const next = { ...node.attrs.values, [f.handle]: v }
                messages.set(next, others(problems(), f.handle))
                update({ values: next })
              },
            }),
          )
          if (field.instructions)
            element(box, 'small', field.instructions, 'hint')
          const note = element(box, 'p', null, 'field-error')
          note.setAttribute('role', 'alert')
          notes.set(f.handle, note)
        }
        showProblems()
        return {
          dom,
          // The editor leaves the fields alone, except for dragging blocks over
          // them. Some fields have rows of their own to drag.
          stopEvent: (e) => {
            const at = e.target as Element
            return e.type.startsWith('drag') || e.type === 'drop'
              ? !!at.closest?.('cms-nested-field,cms-relation-field,.bard .bard')
              : !!at.closest?.('.set-fields,button')
          },
          ignoreMutation: () => true,
          update(next: DocNode) {
            if (
              next.type !== node.type ||
              next.attrs.id !== node.attrs.id ||
              next.attrs.enabled !== node.attrs.enabled ||
              next.attrs.values.type !== values.type
            )
              return false
            node = next
            controls.forEach((sync, key) => sync(node.attrs.values[key]))
            showProblems()
            return true
          },
        }
      }
    },
  })
}
