import './panel.ts'
import Alpine from 'alpinejs'
import { pickAssets } from './asset-browser.ts'
import { startNavigation } from './navigation.ts'
import { loadLibrary, lookup } from './asset-data.ts'
import './access-field.ts'
import './asset-field.ts'
import './asset-manager.ts'
import { bardEditor, destroyEditors } from './bard.ts'
import './blueprint-builder.ts'
import { within } from './controls.ts'
import './custom-field.ts'
import './navigation-editor.ts'
import './nested-field.ts'
import './relation-field.ts'
import { naming, redirects, seo, terms, users } from './forms.ts'
import globals from './globals.ts'
import seoPreview from './seo-preview.ts'
import publish from './publish.ts'
import finder from './finder.ts'
// Last, because it builds the fields on the page with everything above.
import './form-control.ts'

declare global {
  interface Window {
    Alpine: typeof Alpine
    cmsBardEditor: typeof bardEditor
  }
}

Alpine.data('finder', finder)
Alpine.data('globals', globals)
Alpine.data('publish', publish)
Alpine.data('seoPreview', seoPreview)
Alpine.data('naming', naming)
Alpine.data('redirects', redirects)
Alpine.data('terms', terms)
Alpine.data('users', users)
Alpine.data('seo', () => seo(lookup))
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
    const { options, value } = this.$el.dataset
    this.options = JSON.parse(options || '{}')
    const v = JSON.parse(value || 'null')
    this.value = (Array.isArray(v) ? v[0] : v) ?? ''
    const id = String(this.value)
    if (id && !Object.hasOwn(this.options, id)) this.options[id] = id
  },
}))
window.cmsBardEditor = bardEditor
window.Alpine = Alpine
Alpine.start()

function mountPage() {
  document
    .querySelectorAll<HTMLDialogElement>('dialog[data-open]')
    .forEach((dialog) => dialog.showModal())
  for (const root of document.querySelectorAll<HTMLElement>('.bard'))
    // Those inside other fields have been started by them.
    if (!root.closest('cms-form-control'))
      bardEditor(
        root,
        within(
          JSON.parse(root.dataset.problems || '{}'),
          root.dataset.handle || '',
        ),
      )
}
mountPage()
startNavigation(mountPage, (page) => {
  destroyEditors()
  loadLibrary(page)
})
