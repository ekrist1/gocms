import { inOrder, type SetConfig, type SetField } from './fields.ts'

/** Icons to choose between for a set. */
export const setIcons = [
  'Blocks', 'Megaphone', 'Quote', 'CodeXml', 'Image', 'Images', 'Video', 'Music',
  'MousePointerClick', 'Link', 'File', 'Table', 'Columns2', 'LayoutGrid', 'List',
  'ListChecks', 'MessageSquare', 'Mail', 'Users', 'Star', 'Calendar', 'Clock',
  'ChartColumn', 'Percent', 'ShoppingCart', 'CreditCard', 'Package', 'Globe',
  'House', 'Bell', 'TriangleAlert', 'Puzzle',
]

const plain = /^[a-zA-Z_][a-zA-Z0-9_]*$/

function lines(fields: SetField[], from: string, indent: string): string[] {
  return fields.flatMap((row) => {
    // A linked fieldset has no handle of its own.
    if (!row.handle) return []
    const field = typeof row.field === 'object' ? row.field : {}
    const value = plain.test(row.handle)
      ? `${from}.${row.handle}`
      : `(index ${from || '.'} "${row.handle}")`
    const one = Number(field.max_items) === 1
    const block = (start: string, inner: string[]) => [
      `${indent}{{${start} ${value}}}`,
      ...inner.map((line) => indent + '  ' + line),
      `${indent}{{end}}`,
    ]
    const items = one ? 'with' : 'range'
    switch (field.type) {
      case 'assets':
        return block(items, ['<img src="{{.URL}}" alt="{{.Alt}}">'])
      case 'entries':
        return block(items, ['<a href="{{.URI}}">{{.Title}}</a>'])
      case 'terms':
        return block(items, ['<span>{{.Title}}</span>'])
      case 'toggle':
        return block('if', [`<!-- ${field.display || row.handle} is on -->`])
      case 'checkboxes':
      case 'list':
        return block('range', ['<span>{{.}}</span>'])
      case 'date':
        return block('with', ['<time>{{date "2 January 2006" .}}</time>'])
      case 'group':
        return block('with', lines(field.fields as SetField[] ?? [], '', ''))
      case 'grid':
        return block('range', lines(field.fields as SetField[] ?? [], '', ''))
      case 'replicator':
        return block(
          'range',
          inOrder(field.sets).map(([name]) => `{{if eq .type "${name}"}}{{end}}`),
        )
      case 'bard':
      case 'markdown':
        return [`${indent}{{${value}}}`]
    }
    return block('with', ['<p>{{.}}</p>'])
  })
}

/** A Go template to start from, which shows each field of a set. */
export const starterTemplate = (handle: string, set: SetConfig) =>
  [
    `<section class="${handle}">`,
    ...lines(set.fields ?? [], '.Fields', '  '),
    '</section>',
  ].join('\n')
