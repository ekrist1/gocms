import Image from '@tiptap/extension-image'
import type { Editor } from '@tiptap/core'
import { pickAssets, type PickOptions } from './asset-browser.ts'
import { lookup, type Asset } from './asset-data.ts'
import { askForm } from './dialog.ts'

// Show the file behind a container reference, but store only the stable reference.
// The reference goes along when an image is copied, since the address can change.
export const AssetImage = Image.extend({
  addAttributes() {
    return {
      ...this.parent?.(),
      src: {
        default: null,
        parseHTML: (element: HTMLElement) =>
          element.dataset.ref || element.getAttribute('src'),
      },
    }
  },
  renderHTML({ HTMLAttributes }) {
    const attrs = { ...HTMLAttributes }
    const asset = lookup(attrs.src)
    if (asset) {
      attrs['data-ref'] = attrs.src
      attrs.src = asset.preview
    }
    return ['img', attrs]
  },
})

export const imageNode = (item: Asset) => ({
  type: 'image',
  attrs: { src: item.ref, alt: item.alt || '' },
})

export async function insertImages(editor: Editor, options: PickOptions) {
  const items = await pickAssets({ type: 'image', ...options })
  if (items) editor.chain().focus().insertContent(items.map(imageNode)).run()
}

export async function replaceImage(editor: Editor, options: PickOptions) {
  const [item] = (await pickAssets({ type: 'image', max: 1, ...options })) || []
  if (!item) return
  const { alt } = editor.getAttributes('image')
  editor
    .chain()
    .focus()
    .updateAttributes('image', { src: item.ref, alt: item.alt || alt })
    .run()
}

export async function editImage(editor: Editor) {
  const { src, alt, title } = editor.getAttributes('image')
  const values = await askForm<{
    alt: string
    title: string
    src: string
  }>({
    title: 'Image details',
    icon: 'Image',
    action: 'Apply',
    fields: [
      {
        name: 'alt',
        label: 'Alternative text',
        value: alt,
        help: 'Describes the image for people who can’t see it. Leave it blank for decoration.',
      },
      { name: 'title', label: 'Caption', value: title },
      {
        name: 'src',
        label: 'Address or asset reference',
        value: src,
        required: true,
      },
    ],
  })
  if (values)
    editor
      .chain()
      .focus()
      .updateAttributes('image', { ...values, title: values.title || null })
      .run()
}
