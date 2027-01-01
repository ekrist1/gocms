import { Node } from '@tiptap/core'
import type { Node as DocNode } from '@tiptap/pm/model'
import { pickAssets } from './asset-browser.ts'
import { fileIcon, lookup, position } from './asset-data.ts'
import { fieldType, mountField } from './custom-field.ts'
import { choices, type FieldConfig } from './fields.ts'

interface SetField {
  handle: string
  display?: string
  field?: FieldConfig | string
}
interface SetConfig {
  display?: string
  instructions?: string
  icon?: string
  fields?: SetField[]
  /** Blueprints list sets directly, or inside groups. */
  sets?: Record<string, SetConfig>
}
export interface SetDefinition {
  display: string
  instructions?: string
  icon: string
  fields: SetField[]
  group: string
}
type Values = Record<string, unknown> & { type: string }

export function element<K extends keyof HTMLElementTagNameMap>(
  parent: Element | null,
  tag: K,
  text?: string | null,
  cls?: string,
) {
  const el = document.createElement(tag)
  if (text) el.textContent = text
  if (cls) el.className = cls
  parent?.append(el)
  return el
}
export function icon(name: string) {
  const el = document.createElement('cms-icon')
  el.setAttribute('name', name)
  return el
}
export function button(
  parent: Element | null,
  label: string,
  title: string,
  action: () => unknown,
  iconName?: string,
) {
  const btn = element(parent, 'button', iconName ? '' : label)
  btn.type = 'button'
  btn.title = title
  if (iconName) {
    btn.append(icon(iconName))
    btn.setAttribute('aria-label', title)
  }
  // Keep the selection in the editor.
  btn.onmousedown = (e) => e.preventDefault()
  btn.onclick = action
  return btn
}
export const newID = () =>
  crypto.randomUUID?.() ||
  'set_' + crypto.getRandomValues(new Uint32Array(2)).join('_')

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

// Each control returns a function that shows a new value, or null if the type
// has no visual editor.
type Change = (value: unknown) => void
type Show = (value: unknown) => void
function control(
  parent: Element,
  handle: string,
  field: FieldConfig,
  value: unknown,
  change: Change,
): Show | null {
  const type = field.type || 'text'
  if (type === 'assets') return assetControl(parent, field, value, change)
  const custom = fieldType(type)
  if (custom)
    return mountField(
      element(parent, 'div', null, 'custom-field'),
      {
        element: custom.element,
        config: { ...custom.config, ...field },
        value,
        label: field.display || handle,
      },
      change,
    )
  if (value !== null && typeof value === 'object') return null
  let input: HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement
  if (['select', 'radio', 'button_group'].includes(type)) {
    const select = (input = element(parent, 'select', null, 'control'))
    select.add(new Option('Choose…', ''))
    const known = choices(field)
    if (value && !known.some(([key]) => key === value))
      known.push([String(value), String(value)])
    for (const [key, label] of known) select.add(new Option(label, key))
  } else if (
    ['textarea', 'markdown', 'code', 'html'].includes(type) ||
    ['body', 'quote', 'code'].includes(handle)
  ) {
    input = element(parent, 'textarea', null, 'control')
    if (type === 'code') input.classList.add('font-mono')
    input.rows = 3
  } else if (type === 'toggle') {
    input = element(parent, 'input', null, 'switch')
    input.type = 'checkbox'
  } else if (
    ['replicator', 'grid', 'bard', 'group', 'array', 'table'].includes(type)
  ) {
    return null
  } else {
    input = element(parent, 'input', null, 'control')
    if (['date', 'time', 'color'].includes(type)) input.type = type
    if (['integer', 'float'].includes(type)) {
      input.type = 'number'
      input.step = type === 'float' ? 'any' : '1'
    }
  }
  if (field.placeholder && 'placeholder' in input)
    input.placeholder = field.placeholder
  const toggle =
    input instanceof HTMLInputElement && input.type === 'checkbox'
      ? input
      : null
  input.oninput = () =>
    change(
      toggle
        ? toggle.checked
        : input.type !== 'number'
          ? input.value
          : input.value === ''
            ? null
            : Number(input.value),
    )
  return (v) => {
    if (toggle) toggle.checked = !!v
    else if (input.value !== String(v ?? '')) input.value = String(v ?? '')
  }
}

function assetControl(
  parent: Element,
  field: FieldConfig,
  value: unknown,
  change: Change,
): Show {
  const box = element(parent, 'div', null, 'set-assets')
  const single = field.max_items === 1 || typeof value === 'string'
  const show: Show = (v) => {
    box.replaceChildren()
    const refs: string[] = (Array.isArray(v) ? v : [v]).filter(Boolean)
    const save = (list: string[]) => change(single ? (list[0] ?? '') : list)
    refs.forEach((ref, i) => {
      const asset = lookup(
        ref.includes('::') || !field.container
          ? ref
          : field.container + '::' + ref,
      )
      const chip = element(box, 'span', null, 'asset-chip')
      const src = asset?.image
        ? asset.url
        : /^(https?:)?\//.test(ref)
          ? ref
          : ''
      if (src) {
        const img = element(chip, 'img')
        img.src = src
        img.alt = ''
        img.style.objectPosition = position(asset?.focus)
      } else chip.append(icon(asset ? fileIcon(asset) : 'TriangleAlert'))
      element(chip, 'span', asset?.name || ref)
      if (!src && !asset) chip.title = 'This asset is missing'
      button(
        chip,
        '',
        'Remove asset',
        () => save(refs.filter((_, n) => n !== i)),
        'X',
      )
    })
    const pick = button(
      box,
      '',
      single && refs.length ? 'Replace' : 'Choose',
      async () => {
        const items = await pickAssets({
          max: single ? 1 : Math.max(0, (field.max_items || 0) - refs.length),
          container: field.container || '',
        })
        // Always store the container, so the page can resolve the file.
        if (items)
          save(single ? [items[0].ref] : [...refs, ...items.map((i) => i.ref)])
      },
      'Images',
    )
    pick.className = 'secondary'
    pick.append(single && refs.length ? 'Replace' : 'Browse assets')
    if (!single && field.max_items && refs.length >= field.max_items)
      pick.hidden = true
  }
  return show
}

const summary = (values: Values) =>
  Object.entries(values)
    .filter(([k, v]) => k !== 'type' && typeof v === 'string' && v)
    .map(([, v]) => lookup(v)?.name || String(v))
    .join(' · ')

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
        const collapse = button(
          bar,
          '',
          'Collapse or expand',
          () => {
            fields.hidden = !fields.hidden
            collapse.setAttribute('aria-expanded', String(!fields.hidden))
            digest.textContent = fields.hidden ? summary(node.attrs.values) : ''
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
        const hidden: string[] = []
        const list: SetField[] =
          def?.fields ||
          Object.keys(values)
            .filter((k) => k !== 'type')
            .map((handle) => ({ handle }))
        for (const f of list) {
          if (!f.handle) continue
          const field: FieldConfig =
            typeof f.field === 'object' ? f.field : { display: f.display }
          const name = field.display || f.display || f.handle
          // A label would send clicks on the name to the first button inside.
          const several = field.type === 'assets' || !!fieldType(field.type)
          const label = element(
            fields,
            several ? 'div' : 'label',
            null,
            'set-field',
          )
          element(label, 'span', name)
          const sync = control(
            label,
            f.handle,
            field,
            values[f.handle],
            (v) => {
              update({ values: { ...node.attrs.values, [f.handle]: v } })
            },
          )
          if (!sync) {
            label.remove()
            hidden.push(name)
            continue
          }
          if (field.instructions)
            element(label, 'small', field.instructions, 'hint')
          controls.set(f.handle, sync)
          sync(values[f.handle])
        }
        if (hidden.length)
          element(
            fields,
            'p',
            hidden.join(', ') + ': edit in JSON mode.',
            'hint',
          )
        return {
          dom,
          stopEvent: (e) =>
            !!(e.target as Element).closest(
              'input,textarea,button,select,.custom-field',
            ) &&
            !e.type.startsWith('drag'),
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
