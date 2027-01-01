import type { AlpineComponent } from 'alpinejs'

interface Row {
  key: string
  type: 'Text' | 'JSON'
  value: string
}

// Preserve nested values, booleans and numbers when editing a global set.
export default function globals(): AlpineComponent<{
  rows: Row[]
  error: string
  raw: string | null
  load(text: string): void
  serialize(): string
  toggle(): void
  submit(event: Event): void
}> {
  return {
    rows: [],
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
        this.rows = Object.entries(data).map(([key, value]) => ({
          key,
          type: typeof value === 'string' ? 'Text' : 'JSON',
          value:
            typeof value === 'string' ? value : JSON.stringify(value, null, 2),
        }))
        this.raw = null
        this.error = ''
      } catch (e) {
        this.error = (e as Error).message
      }
    },
    serialize() {
      const values = new Map<string, unknown>()
      for (const row of this.rows) {
        if (!row.key.trim() || values.has(row.key))
          throw Error('Give each setting a unique key.')
        values.set(
          row.key,
          row.type === 'Text' ? row.value : JSON.parse(row.value),
        )
      }
      return JSON.stringify(Object.fromEntries(values), null, 2)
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
