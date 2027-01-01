import Image from '@tiptap/extension-image'
import { lookup, pickAssets } from './assets.js'
import { askForm } from './dialog.js'

// Show the file behind a container reference, but store only the stable reference.
export const AssetImage = Image.extend({
  renderHTML({ HTMLAttributes }) {
    const attrs = { ...HTMLAttributes }
    const asset = lookup(attrs.src)
    if (asset) attrs.src = asset.url
    return ['img', attrs]
  },
})

export const imageNode = (item) => ({
  type: 'image',
  attrs: { src: item.ref, alt: item.alt || '' },
})

export async function insertImages(editor, options) {
  const items = await pickAssets({ type: 'image', ...options })
  if (items) editor.chain().focus().insertContent(items.map(imageNode)).run()
}

export async function replaceImage(editor, options) {
  const [item] = (await pickAssets({ type: 'image', max: 1, ...options })) || []
  if (!item) return
  const { alt } = editor.getAttributes('image')
  editor
    .chain()
    .focus()
    .updateAttributes('image', { src: item.ref, alt: item.alt || alt })
    .run()
}

export async function editImage(editor) {
  const { src, alt, title } = editor.getAttributes('image')
  const values = await askForm({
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
