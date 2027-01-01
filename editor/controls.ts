import { pickAssets } from './asset-browser.ts'
import { fileIcon, lookup, position } from './asset-data.ts'
import { bardEditor } from './bard.ts'
import { fieldType, mountField } from './custom-field.ts'
import { button, element, icon } from './dom.ts'
import {
  choices,
  type FieldConfig,
  type SetConfig,
  type SetField,
} from './fields.ts'

export type Change = (value: unknown) => void
/** Shows a value that was changed elsewhere, such as by undo. */
export type Show = (value: unknown) => void
/** Messages by the path of a field inside another one, such as "0.title". */
export type Problems = Record<string, string[]>

export interface ControlOptions {
  handle: string
  field: FieldConfig
  value: unknown
  change: Change
  /** For the input that a label points to. */
  id: string
  label: string
  problems?: Problems
}

export const configOf = (f: SetField): FieldConfig =>
  typeof f.field === 'object' ? f.field : { display: f.display }

/** The fields of a grid, group or set. */
export function subfields(config: object | undefined): SetField[] {
  const fields = config && 'fields' in config ? config.fields : null
  return Array.isArray(fields) ? fields.filter((f) => f?.handle) : []
}

/** The sets of a field by handle. Blueprints can put them in groups. */
export function flatSets(sets: unknown): Record<string, SetConfig> {
  const out: Record<string, SetConfig> = {}
  for (const [key, set] of Object.entries(
    (sets || {}) as Record<string, SetConfig>,
  ))
    if (set?.sets) Object.assign(out, flatSets(set.sets))
    else if (set) out[key] = set
  return out
}

const isObject = (v: unknown): v is Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v)
const isRows = (v: unknown) => v == null || (Array.isArray(v) && v.every(isObject))
const isTexts = (v: unknown): v is string[] =>
  Array.isArray(v) && v.every((item) => typeof item === 'string')

/** Shows messages that have no field beside them, as when editing JSON. */
export function problemList(parent: Element, problems: Problems) {
  for (const [path, messages] of Object.entries(problems))
    for (const text of messages)
      element(parent, 'p', `${path}: ${text}`, 'field-error').setAttribute(
        'role',
        'alert',
      )
}

/** A line of text that tells folded rows and sets apart. */
export function summary(fields: SetField[], values: Record<string, unknown>) {
  const unclear = ['entries', 'terms', 'color', 'toggle']
  return fields
    .filter((f) => !unclear.includes(configOf(f).type ?? ''))
    .map((f) => values[f.handle])
    .filter((v): v is string => typeof v === 'string' && v !== '')
    .map((v) => lookup(v)?.name || v)
    .join(' · ')
}

/**
 * Puts the control for a field in parent. This is how fields are edited inside
 * grids, groups, replicators and rich text sets. A value that the type's control
 * can't hold is edited as JSON, so that it isn't damaged.
 */
export function control(parent: Element, options: ControlOptions): Show {
  const { field, value, change, id, label } = options
  const type = field.type || 'text'
  const scalar = value === null || typeof value !== 'object'

  const custom = fieldType(type)
  if (custom)
    return mountField(
      element(parent, 'div', null, 'custom-field'),
      {
        element: custom.element,
        config: { ...custom.config, ...field },
        value,
        label,
        id,
      },
      change,
    )
  switch (type) {
    case 'assets':
      if (scalar || isTexts(value)) return assetControl(parent, options)
      break
    case 'entries':
    case 'terms':
      if (scalar || isTexts(value)) return relationControl(parent, options)
      break
    case 'grid':
    case 'replicator':
    case 'group': {
      const defined =
        type === 'replicator'
          ? Object.keys(flatSets(field.sets)).length
          : subfields(field).length
      const fits = type === 'group' ? value == null || isObject(value) : isRows(value)
      if (defined && fits) return nestedControl(parent, options)
      break
    }
    case 'bard':
      if (scalar || Array.isArray(value) || (isObject(value) && value.type === 'doc'))
        return bardControl(parent, options)
      break
    case 'checkboxes':
      if (scalar || isTexts(value)) return checkControl(parent, options)
      break
    case 'list':
      if (scalar || (isTexts(value) && !value.some((v) => v.includes(','))))
        return listControl(parent, options)
      break
    case 'array':
    case 'table':
      break
    default:
      if (type === 'select' && field.multiple && (scalar || isTexts(value)))
        return checkControl(parent, options)
      if (scalar) return inputControl(parent, options)
  }
  return jsonControl(parent, options)
}

function inputControl(
  parent: Element,
  { handle, field, value, change, id }: ControlOptions,
): Show {
  const { type = 'text' } = field
  let input: HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement
  if (['select', 'radio', 'button_group'].includes(type)) {
    const select = (input = element(parent, 'select', null, 'control'))
    select.add(new Option('Choose…', ''))
    const known = choices(field)
    if (value && !known.some(([key]) => key === String(value)))
      known.push([String(value), String(value)])
    for (const [key, label] of known) select.add(new Option(label, key))
  } else if (
    ['textarea', 'markdown', 'code', 'html', 'yaml'].includes(type) ||
    // Older sets don't say what type their fields have.
    (!field.type && ['body', 'quote', 'code'].includes(handle))
  ) {
    input = element(parent, 'textarea', null, 'control')
    if (type === 'code') input.classList.add('font-mono')
    input.rows = 3
  } else if (type === 'toggle') {
    input = element(parent, 'input', null, 'switch')
    input.type = 'checkbox'
    input.setAttribute('role', 'switch')
  } else {
    input = element(parent, 'input', null, 'control')
    if (['date', 'time', 'color'].includes(type)) input.type = type
    if (['integer', 'float', 'range'].includes(type)) {
      input.type = 'number'
      input.step = type === 'integer' ? '1' : 'any'
    }
  }
  input.id = id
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
  const show: Show = (v) => {
    if (toggle) toggle.checked = !!v
    else if (input.value !== String(v ?? '')) input.value = String(v ?? '')
  }
  show(value)
  return show
}

function checkControl(
  parent: Element,
  { field, value, change, id, label }: ControlOptions,
): Show {
  const box = element(parent, 'div', null, 'check-list')
  box.setAttribute('role', 'group')
  box.setAttribute('aria-label', label)
  const listed = (v: unknown) =>
    (Array.isArray(v) ? v : v == null || v === '' ? [] : [v]).map(String)
  const known = choices(field)
  // Keep what was chosen before its option was removed.
  for (const key of listed(value))
    if (!known.some(([k]) => k === key)) known.push([key, key])
  const inputs = known.map(([, name], i) => {
    const row = element(box, 'label')
    const input = element(row, 'input')
    input.type = 'checkbox'
    if (!i) input.id = id
    input.oninput = () =>
      change(known.map(([k]) => k).filter((_, n) => inputs[n].checked))
    row.append(name)
    return input
  })
  if (!known.length)
    element(box, 'p', 'Add options to this field in its blueprint.', 'hint')
  const show: Show = (v) => {
    const on = listed(v)
    inputs.forEach((input, i) => (input.checked = on.includes(known[i][0])))
  }
  show(value)
  return show
}

function listControl(
  parent: Element,
  { value, change, id, field }: ControlOptions,
): Show {
  const input = element(parent, 'input', null, 'control')
  input.id = id
  input.placeholder = field.placeholder || 'Comma-separated values'
  const read = () =>
    input.value
      .split(',')
      .map((v) => v.trim())
      .filter(Boolean)
  input.oninput = () => change(read())
  const show: Show = (v) => {
    const list = isTexts(v) ? v : v ? [String(v)] : []
    // Typing a comma doesn't change the list, and shouldn't be undone.
    if (JSON.stringify(list) !== JSON.stringify(read()))
      input.value = list.join(', ')
  }
  show(value)
  return show
}

function jsonControl(
  parent: Element,
  { value, change, id, problems = {} }: ControlOptions,
): Show {
  const input = element(parent, 'textarea', null, 'control font-mono')
  input.id = id
  input.rows = 5
  input.spellcheck = false
  const note = element(parent, 'small', null, 'field-error')
  note.setAttribute('role', 'alert')
  problemList(parent, problems)
  let latest = ''
  input.oninput = () => {
    try {
      const next = JSON.parse(input.value.trim() || 'null')
      note.textContent = ''
      latest = JSON.stringify(next)
      change(next)
    } catch {
      note.textContent =
        'This isn’t valid JSON. Until it is, the last valid value is saved.'
    }
  }
  const show: Show = (v) => {
    const text = JSON.stringify(v ?? null)
    if (text === latest) return
    latest = text
    input.value = v == null ? '' : JSON.stringify(v, null, 2)
  }
  show(value)
  return show
}

function bardControl(
  parent: Element,
  { field, value, change, label, problems = {} }: ControlOptions,
): Show {
  // They are about the first value only.
  let messages = problems
  const box = element(parent, 'div')
  let latest = ''
  let destroy = () => {}
  const show: Show = (v) => {
    const text = JSON.stringify(v ?? null)
    if (text === latest) return
    latest = text
    destroy()
    box.replaceChildren()
    const root = element(box, 'div', null, 'bard')
    root.dataset.sets = JSON.stringify(field.sets || {})
    root.dataset.config = JSON.stringify(field)
    root.dataset.label = label
    const source = element(root, 'textarea', null, 'control')
    source.rows = 8
    source.value = JSON.stringify(
      typeof v === 'string' && v
        ? [{ type: 'paragraph', content: [{ type: 'text', text: v }] }]
        : v || [],
    )
    source.addEventListener('input', (e) => {
      // Ignore rich text inside this one's sets.
      if (e.target !== source) return
      try {
        const next = JSON.parse(source.value)
        latest = JSON.stringify(next)
        change(next)
      } catch {} // it is being typed, in JSON mode
    })
    destroy = bardEditor(root, messages)
    messages = {}
  }
  show(value)
  return show
}

function relationControl(
  parent: Element,
  { field, value, change, id, label }: ControlOptions,
): Show {
  const el = document.createElement('cms-relation-field')
  const list = (v: unknown): string[] =>
    Array.isArray(v) ? v : typeof v === 'string' && v ? [v] : []
  el.source = field.type === 'terms' ? 'terms' : 'entries'
  el.from = [
    ...list(field.type === 'terms' ? field.taxonomies : field.collections),
    ...(field.type === 'terms' ? list(field.taxonomy) : []),
  ].join(',')
  el.site =
    document.querySelector<HTMLElement>('form[data-site]')?.dataset.site || ''
  // As the server decides it for fields that aren't inside others.
  el.multiple =
    field.max_items !== 1 &&
    !(typeof value === 'string' && value && !field.max_items)
  el.max = field.max_items || 0
  el.inputId = id
  el.label = label
  el.value = value ?? null
  el.lookup = true
  el.addEventListener('input', (e) => {
    if (e.target === el) change(el.value)
  })
  parent.append(el)
  return (v) => (el.value = v ?? null)
}

function nestedControl(
  parent: Element,
  { field, value, change, problems = {}, label }: ControlOptions,
): Show {
  const el = document.createElement('cms-nested-field')
  el.field = field
  el.value = value
  el.problems = problems
  el.change = change
  el.label = label
  parent.append(el)
  return (v) => (el.value = v)
}

function assetControl(
  parent: Element,
  { field, value, change, id }: ControlOptions,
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
    pick.id = id
    pick.className = 'secondary'
    pick.append(single && refs.length ? 'Replace' : 'Browse assets')
    if (!single && field.max_items && refs.length >= field.max_items)
      pick.hidden = true
  }
  show(value)
  return show
}

/** The messages for the fields inside a path. */
export function within(problems: Problems, path: string): Problems {
  return Object.fromEntries(
    Object.entries(problems)
      .filter(([key]) => key.startsWith(path + '.'))
      .map(([key, messages]) => [key.slice(path.length + 1), messages]),
  )
}
