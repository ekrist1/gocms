import './panel.ts'
import Alpine from 'alpinejs'
import { pickAssets } from './asset-browser.ts'
import './asset-field.ts'
import './asset-manager.ts'
import { bardEditor } from './bard.ts'
import './blueprint-builder.ts'
import './custom-field.ts'
import './navigation-editor.ts'
import './relation-field.ts'
import globals from './globals.ts'
import publish from './publish.ts'

declare global {
  interface Window {
    Alpine: typeof Alpine
    cmsBardEditor: typeof bardEditor
  }
}

Alpine.data('globals', globals)
Alpine.data('publish', publish)
// A text input for an image address, with a button to pick an asset instead.
Alpine.data('assetInput', () => ({
  async browse() {
    const [image] = (await pickAssets({ max: 1, type: 'image' })) || []
    if (!image) return
    const input = this.$refs.input as HTMLInputElement
    input.value = image.ref
    input.dispatchEvent(new Event('input', { bubbles: true }))
  },
}))
Alpine.data('choices', () => ({
  options: {} as Record<string, string>,
  value: '' as unknown,
  init() {
    const { options, value, multiple } = this.$el.dataset
    this.options = JSON.parse(options || '{}')
    const v = JSON.parse(value || 'null')
    const list = Array.isArray(v) ? v : v == null || v === '' ? [] : [v]
    for (const id of list)
      if (!Object.hasOwn(this.options, id)) this.options[id] = id
    this.value = multiple === 'true' ? list : (list[0] ?? '')
  },
}))
window.cmsBardEditor = bardEditor
window.Alpine = Alpine
Alpine.start()

document.querySelectorAll<HTMLElement>('.bard').forEach(bardEditor)
