import { Node } from '@tiptap/core'
import type { Node as DocNode } from '@tiptap/pm/model'
import { configOf, control, summary, type Show } from './controls.ts'
import { button, element, icon, newID } from './dom.ts'
import type { SetConfig, SetField } from './fields.ts'

export interface SetDefinition {
  display: string
  instructions?: string
  icon: string
  fields: SetField[]
  group: string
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
// These match the set templates in the Go renderer.
const defaults: Record<string, SetConfig> = {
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
export function setDefinitions(config: Record<string, SetConfig>) {
  const sets: Record<string, SetDefinition> = {}
  const add = (key: string, def: SetConfig, group: string) => {
    const base = defaults[key]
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
      icon: base?.icon || 'Blocks',
      fields,
      group,
    }
  }
  for (const [key, def] of Object.entries(defaults)) add(key, def, 'Sets')
  for (const [key, def] of Object.entries(config)) {
    if (def.sets)
      for (const [k, d] of Object.entries(def.sets))
        add(k, d, def.display || key)
    else add(key, def, 'Sets')
  }
  return sets
}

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
              change: (v) =>
                update({ values: { ...node.attrs.values, [f.handle]: v } }),
            }),
          )
          if (field.instructions)
            element(box, 'small', field.instructions, 'hint')
        }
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
            return true
          },
        }
      }
    },
  })
}
