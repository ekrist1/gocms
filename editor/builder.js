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
    close() {
      if (!this.dirty || confirm('Discard your changes?')) {
        this.item = null
        this.dirty = false
      }
    },
    addTab() {
      const name = prompt('Tab name')?.trim()
      if (!name) return
      const key = slug(name)
      if (key in this.item.Data.tabs) return alert('Choose a unique tab name.')
      this.item.Data.tabs[key] = tab(name)
      this.current = key
      this.selected = null
      this.dirty = true
    },
    addSection() {
      this.sections.push(section())
      this.dirty = true
    },
    add(s, importSet) {
      s.fields.push(
        importSet
          ? { import: this.sets[0].Handle }
          : { handle: '', field: { type: 'text', display: '' } },
      )
      this.selected = s.fields.at(-1)
      this.dirty = true
    },
    move(list, i, delta) {
      if (i + delta < 0 || i + delta >= list.length) return
      list.splice(i + delta, 0, ...list.splice(i, 1))
      this.dirty = true
    },
    remove(list, i) {
      if (!confirm('Remove from this form? Existing entry data will be kept.'))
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
        location.assign(this.$refs.form.action)
      } catch (e) {
        this.error = e.message
      }
    },
  }
}
