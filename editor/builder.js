import { ask } from './dialog.js'
const section = () => ({ display: 'Content', fields: [] })
const tab = (display) => ({ display, sections: [section()] })
const slug = (text) =>
  text
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, '_')
const copy = (value) => JSON.parse(JSON.stringify(value))

export default function builder() {
  return {
    items: [],
    item: null,
    current: 'main',
    selected: null,
    kind: 'Blueprint',
    fieldError: '',
    editingIndex: -1,
    editingSection: null,
    sectionDraft: null,
    dragIndex: null,
    query: '',
    raw: null,
    error: '',
    dirty: false,
    types:
      'text textarea bard markdown integer float toggle select radio button_group checkboxes date time color list assets entries terms link code'.split(
        ' ',
      ),
    init() {
      this.items = JSON.parse(this.$el.dataset.catalog)
      this.kind = this.$el.dataset.kind
    },
    get groups() {
      const groups = new Map()
      for (const row of this.items) {
        if (
          row.Kind !== this.kind ||
          ![row.Title, row.Namespace, row.Handle]
            .join(' ')
            .toLowerCase()
            .includes(this.query.trim().toLowerCase())
        )
          continue
        const [type, ...rest] = row.Namespace.split('.')
        const group = type || 'Fieldsets'
        if (!groups.has(group)) groups.set(group, { name: group, rows: [] })
        groups
          .get(group)
          .rows.push({ ...row, owner: rest.join('.') || row.Handle })
      }
      return [...groups.values()]
    },
    icon(field) {
      if (field.import) return 'Link2'
      return (
        {
          text: 'Type',
          textarea: 'AlignLeft',
          bard: 'SquarePen',
          markdown: 'AlignLeft',
          date: 'Calendar',
          link: 'Link2',
          toggle: 'ToggleLeft',
          assets: 'Images',
          terms: 'Tags',
          select: 'ListChecks',
          integer: 'Hash',
          float: 'Hash',
          code: 'CodeXml',
        }[field.field?.type] || 'FileText'
      )
    },
    get isSet() {
      return this.item?.Kind === 'Fieldset'
    },
    get sets() {
      return this.items.filter(
        (i) => i.Kind === 'Fieldset' && i.Handle !== this.item?.Handle,
      )
    },
    get sections() {
      if (!this.item) return []
      return this.isSet
        ? [this.item.Data]
        : this.item.Data.tabs?.[this.current]?.sections || []
    },
    open(item) {
      this.item = copy(item)
      this.item.Data ??= {}
      this.selected = this.raw = null
      this.error = ''
      this.dirty = false
      const data = this.item.Data
      if (this.isSet) {
        data.fields ??= []
        return
      }
      if (!data.tabs || !Object.keys(data.tabs).length) {
        data.tabs = {
          main: {
            display: 'Main',
            sections: data.sections || [
              { display: 'Content', fields: data.fields || [] },
            ],
          },
        }
        delete data.sections
        delete data.fields
      }
      for (const t of Object.values(data.tabs)) {
        if (!t.sections) {
          t.sections = [{ fields: t.fields || [] }]
          delete t.fields
        }
        for (const s of t.sections) s.fields ??= []
      }
      this.current = Object.keys(data.tabs).sort((a, b) =>
        a === 'main' ? -1 : b === 'main' ? 1 : a.localeCompare(b),
      )[0]
    },
    create(Kind) {
      const Data =
        Kind === 'Fieldset' ? { fields: [] } : { tabs: { main: tab('Main') } }
      if (Data.tabs)
        Data.tabs.main.sections[0].fields.push(
          {
            handle: 'title',
            field: { display: 'Title', type: 'text', validate: ['required'] },
          },
          { handle: 'content', field: { display: 'Content', type: 'bard' } },
        )
      this.open({ Kind, ID: 0, Title: '', Handle: '', Namespace: '', Data })
    },
    async close() {
      if (
        this.dirty &&
        !(await ask({
          title: 'Discard changes?',
          description: 'Your edits to this form will be lost.',
          action: 'Discard',
          destructive: true,
        }))
      )
        return
      this.item = null
      this.dirty = false
    },
    async editTab(rename = false) {
      const tabs = this.item.Data.tabs
      const name = await ask({
        title: rename ? 'Rename tab' : 'Add tab',
        label: 'Tab name',
        value: rename ? tabs[this.current].display || this.current : '',
        action: rename ? 'Rename' : 'Add tab',
        validate: (value) => {
          if (!value) return 'Enter a tab name.'
          if (
            (!rename && slug(value) in tabs) ||
            Object.entries(tabs).some(
              ([k, t]) =>
                (!rename || k !== this.current) &&
                (t.display || k).toLowerCase() === value.toLowerCase(),
            )
          )
            return 'Choose a unique tab name.'
        },
      })
      if (!name) return
      if (rename) tabs[this.current].display = name
      else {
        this.current = slug(name)
        tabs[this.current] = tab(name)
      }
      this.dirty = true
    },
    async removeTab() {
      if (
        !(await ask({
          title: 'Remove this tab?',
          description:
            'All sections and fields on this tab will be removed from the form. Existing entry data will be kept.',
          action: 'Remove tab',
          destructive: true,
        }))
      )
        return
      const tabs = this.item.Data.tabs
      const old = this.current
      this.current = Object.keys(tabs).find((k) => k !== old)
      delete tabs[old]
      this.dirty = true
    },
    editSection(index = -1) {
      this.sectionIndex = index
      this.sectionDraft = index < 0 ? section() : copy(this.sections[index])
      this.$nextTick(() => this.$refs.sectionEditor.showModal())
    },
    applySection() {
      if (this.sectionIndex < 0) this.sections.push(this.sectionDraft)
      else this.sections[this.sectionIndex] = this.sectionDraft
      this.dirty = true
      this.$refs.sectionEditor.close()
    },
    editField(s, index = -1, importSet = false) {
      this.editingSection = s
      this.editingIndex = index
      this.fieldError = ''
      this.selected =
        index >= 0
          ? copy(s.fields[index])
          : importSet
            ? { import: this.sets[0].Handle }
            : { handle: '', field: { type: 'text', display: '', width: 100 } }
      this.$nextTick(() => this.$refs.fieldEditor.showModal())
    },
    applyField() {
      const f = this.selected
      if (!f.import) {
        f.handle = f.handle?.trim() || slug(f.field.display || '')
        if (!/^[a-zA-Z0-9_-]+$/.test(f.handle)) {
          this.fieldError =
            'Use letters, digits, underscores or hyphens for the handle.'
          return
        }
        const groups = this.isSet
          ? this.sections
          : Object.values(this.item.Data.tabs).flatMap((t) => t.sections)
        if (
          groups.some((s) =>
            s.fields.some(
              (other, i) =>
                other.handle === f.handle &&
                (s !== this.editingSection || i !== this.editingIndex),
            ),
          )
        ) {
          this.fieldError = 'This handle is already in use.'
          return
        }
      }
      const fields = this.editingSection.fields
      if (this.editingIndex < 0) fields.push(f)
      else fields.splice(this.editingIndex, 1, f)
      this.dirty = true
      this.$refs.fieldEditor.close()
    },
    duplicate(s, index) {
      const field = copy(s.fields[index])
      field.handle += '_copy'
      if (typeof field.field === 'object')
        field.field.display =
          (field.field.display || s.fields[index].handle) + ' copy'
      this.editField(s)
      this.selected = field
    },
    drop(s, index) {
      if (this.dragIndex !== null && this.dragSection === s)
        this.move(s.fields, this.dragIndex, index - this.dragIndex)
      this.dragIndex = null
    },
    move(list, i, delta) {
      if (i + delta < 0 || i + delta >= list.length) return
      list.splice(i + delta, 0, ...list.splice(i, 1))
      this.dirty = true
    },
    async remove(list, i) {
      const type = list[i].fields ? 'section' : 'field'
      if (
        !(await ask({
          title: 'Remove this ' + type + '?',
          description: 'Existing entry data will be kept.',
          action: 'Remove ' + type,
          destructive: true,
        }))
      )
        return
      list.splice(i, 1)
      this.selected = null
      this.dirty = true
    },
    required(f, checked) {
      const rules = this.rules(f)
        .split('|')
        .filter((r) => r && r !== 'required')
      if (checked) rules.unshift('required')
      f.validate = rules
    },
    rules(f) {
      return Array.isArray(f.validate) ? f.validate.join('|') : f.validate || ''
    },
    options(f) {
      if (Array.isArray(f.options))
        return f.options
          .map((o) =>
            typeof o === 'string'
              ? o + '=' + o
              : o.key !== undefined
                ? o.key + '=' + o.value
                : o.value + '=' + o.label,
          )
          .join('\n')
      return Object.entries(f.options || {})
        .map(([k, v]) => k + '=' + v)
        .join('\n')
    },
    setOptions(f, text) {
      f.options = Object.fromEntries(
        text
          .split('\n')
          .filter(Boolean)
          .map((line) => {
            const [key, ...label] = line.split('=')
            return [key.trim(), label.join('=').trim() || key.trim()]
          }),
      )
    },
    async save() {
      this.error = ''
      try {
        const data = this.raw === null ? this.item.Data : JSON.parse(this.raw)
        const seen = new Set()
        const groups = this.isSet
          ? [data]
          : Object.values(data.tabs).flatMap((t) => t.sections)
        if (!groups.length) throw Error('Add a section before saving.')
        for (const group of groups)
          for (const f of group.fields) {
            if (f.import) continue
            if (!/^[a-zA-Z0-9_-]+$/.test(f.handle || '') || seen.has(f.handle))
              throw Error(
                'Each field needs a unique handle using letters, digits, underscores or hyphens.',
              )
            seen.add(f.handle)
          }
        const body = new FormData(this.$refs.form)
        body.set('data_json', JSON.stringify(data))
        const response = await fetch(this.$refs.form.action, {
          method: 'POST',
          body: new URLSearchParams(body),
        })
        if (!response.ok || response.url.endsWith('/login'))
          throw Error(
            'Could not save. Check your access, handles and fieldset imports.',
          )
        this.dirty = false
        location.assign(
          this.$refs.form.action + (this.isSet ? '?kind=fieldset' : ''),
        )
      } catch (e) {
        this.error = e.message
      }
    },
  }
}
