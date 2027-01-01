// Field definitions as blueprints store them. They keep settings that the
// control panel doesn't know, so the types are open.
export interface FieldConfig {
  type?: string
  display?: string
  instructions?: string
  placeholder?: string
  width?: number
  validate?: string | string[]
  options?:
    | Record<string, string>
    | (string | { key?: string; value?: string; label?: string })[]
  max_items?: number
  container?: string
  [key: string]: unknown
}

// The values and labels of a field's options, in any of Statamic's notations.
export function choices({ options }: FieldConfig): [string, string][] {
  if (!Array.isArray(options)) return Object.entries(options || {})
  return options.map((o) => {
    if (typeof o !== 'object') return [String(o), String(o)]
    const key = o.key ?? o.value ?? ''
    return [key, (o.key === undefined ? o.label : o.value) ?? key]
  })
}
