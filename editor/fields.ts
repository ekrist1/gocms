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
  multiple?: boolean
  default?: unknown
  [key: string]: unknown
}

/** A field inside another one: in a grid, group or set. */
export interface SetField {
  handle: string
  /** Older blueprints describe the fields of sets with a label only. */
  display?: string
  field?: FieldConfig | string
}
export interface SetConfig {
  display?: string
  instructions?: string
  icon?: string
  /** Its place in the list. The database doesn't keep the order of an object. */
  order?: number
  /** In a blueprint: the set is in the library, under the same handle. */
  shared?: boolean
  fields?: SetField[]
  /** Blueprints list sets directly, or inside groups. */
  sets?: Record<string, SetConfig>
}

/** The sets of an object in the order they were given, then by handle. */
export function inOrder(sets: unknown): [string, SetConfig][] {
  const at = (set: SetConfig) =>
    typeof set.order === 'number' ? set.order : Number.MAX_SAFE_INTEGER
  return Object.entries((sets || {}) as Record<string, SetConfig | null>)
    .filter(
      (entry): entry is [string, SetConfig] =>
        !!entry[1] && typeof entry[1] === 'object',
    )
    .sort(([, a], [, b]) => at(a) - at(b))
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
