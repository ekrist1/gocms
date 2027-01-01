import './panel.js'
import globals from './globals.js'
import Alpine from 'alpinejs'
import builder from './builder.js'
import { assetBrowser, assetField, assetInput, assetManager } from './assets.js'
import { bardEditor } from './bard.js'

Alpine.data('builder', builder)
Alpine.data('globals', globals)
Alpine.data('assetBrowser', assetBrowser)
Alpine.data('assetField', assetField)
Alpine.data('assetInput', assetInput)
Alpine.data('assetManager', assetManager)
Alpine.data('choices', () => ({
  options: {},
  value: null,
  init() {
    const { options, value, multiple } = this.$el.dataset
    this.options = JSON.parse(options)
    const v = JSON.parse(value)
    const list = Array.isArray(v) ? v : v == null || v === '' ? [] : [v]
    for (const id of list)
      if (!Object.hasOwn(this.options, id)) this.options[id] = id
    this.value = multiple === 'true' ? list : (list[0] ?? '')
  },
}))
Alpine.data('publish', () => ({
  dirty: false,
  published: false,
  live: false,
  small: false,
  status: '',
  tab: 0,
  version: 0,
  init() {
    this.tab = Number(this.$el.dataset.tab)
    this.published = this.$el.dataset.published === 'true'
    this.$el.addEventListener('cms-theme', () => {
      if (this.live) this.refresh()
    })
  },
  changed() {
    this.dirty = true
    clearTimeout(this.timer)
    if (this.live) this.timer = setTimeout(() => this.refresh(), 400)
  },
  async refresh() {
    const version = ++this.version
    const form = this.$root
    this.status = 'Refreshing…'
    try {
      const response = await fetch(form.dataset.preview, {
        method: 'POST',
        body: new URLSearchParams(new FormData(form)),
        headers: { 'X-Requested-With': 'XMLHttpRequest', Accept: 'text/html' },
        redirect: 'error',
      })
      if (!response.ok)
        throw Error(
          response.status === 419
            ? 'Session expired. Sign in again.'
            : 'Preview failed (HTTP ' +
                response.status +
                '). Check the field values.',
        )
      const html = await response.text()
      if (version !== this.version) return
      const theme = document.documentElement.dataset.theme
      this.$refs.page.srcdoc = ['dark', 'light'].includes(theme)
        ? html.replace(/<html\b/i, '<html data-theme="' + theme + '"')
        : html
      this.status = 'Preview · unsaved'
    } catch (error) {
      if (version === this.version)
        this.status =
          error.message || 'Preview unavailable. Check field values and access.'
    }
  },
}))
window.cmsBardEditor = bardEditor
window.Alpine = Alpine
Alpine.start()

document.querySelectorAll('.bard').forEach(window.cmsBardEditor)
