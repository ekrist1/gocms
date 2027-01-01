import type { AlpineComponent } from 'alpinejs'

const types = ['Text', 'Long text', 'Number', 'Switch', 'Data'] as const
type Type = (typeof types)[number]
interface Row {
  key: string
  type: Type
  /** As it is typed. A switch is "true" or "false", and data is JSON. */
  value: string
}

function describe(key: string, value: unknown): Row {
  if (typeof value === 'string')
    return {
      key,
      type: value.length > 80 || value.includes('\n') ? 'Long text' : 'Text',
      value,
    }
  if (typeof value === 'number')
    return { key, type: 'Number', value: String(value) }
  if (typeof value === 'boolean')
    return { key, type: 'Switch', value: String(value) }
  return { key, type: 'Data', value: JSON.stringify(value, null, 2) }
}

function valueOf({ key, type, value }: Row): unknown {
  switch (type) {
    case 'Number': {
      const n = Number(value)
      if (String(value).trim() === '' || !Number.isFinite(n))
        throw Error(`Enter a number for “${key}”.`)
      return n
    }
    case 'Switch':
      return value === 'true'
    case 'Data':
      try {
        return JSON.parse(value)
      } catch {
        throw Error(`The data in “${key}” isn’t valid JSON.`)
      }
  }
  return value
}

// The values of a global set. Lists, numbers and the like keep their type.
export default function globals(): AlpineComponent<{
  types: readonly Type[]
  rows: Row[]
  dirty: boolean
  error: string
  raw: string | null
  load(text: string): void
  serialize(): string
  add(): void
  retype(row: Row, type: Type): void
  toggle(): void
  submit(event: Event): void
}> {
  return {
    types,
    rows: [],
    dirty: false,
    error: '',
    raw: null,
    init() {
      this.load(this.$el.dataset.values || '{}')
    },
    load(text) {
      try {
        const data = JSON.parse(text)
        if (!data || Array.isArray(data) || typeof data !== 'object')
          throw Error('Expected a JSON object.')
        this.rows = Object.entries(data).map(([key, value]) =>
          describe(key, value),
        )
        this.raw = null
        this.error = ''
      } catch (e) {
        this.error = (e as Error).message
      }
    },
    serialize() {
      const values = new Map<string, unknown>()
      for (const row of this.rows) {
        const key = row.key.trim()
        if (!key) throw Error('Give each value a name.')
        if (values.has(key))
          throw Error(`Each name must be unique. “${key}” is used twice.`)
        values.set(key, valueOf({ ...row, key }))
      }
      return JSON.stringify(Object.fromEntries(values), null, 2)
    },
    add() {
      this.rows.push({ key: '', type: 'Text', value: '' })
      this.$nextTick(() => {
        const names = this.$root.querySelectorAll<HTMLInputElement>(
          '.value-row > input',
        )
        names[names.length - 1]?.focus()
      })
    },
    retype(row, type) {
      // Text that isn't JSON becomes JSON text, so that it can be saved.
      if (type === 'Data')
        try {
          JSON.parse(row.value)
        } catch {
          row.value = JSON.stringify(row.value)
        }
      if (type === 'Switch') row.value = String(row.value === 'true')
      row.type = type
    },
    toggle() {
      if (this.raw !== null) return this.load(this.raw)
      try {
        this.raw = this.serialize()
        this.error = ''
      } catch (e) {
        this.error = (e as Error).message
      }
    },
    submit(event) {
      try {
        if (this.raw !== null) this.load(this.raw)
        else this.error = ''
        if (this.error) throw Error(this.error)
        ;(this.$refs.payload as HTMLInputElement).value = this.serialize()
      } catch (e) {
        event.preventDefault()
        this.error = (e as Error).message
      }
    },
  }
}
