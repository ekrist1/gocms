import Image from '@tiptap/extension-image'

// Resolve container references for display only. Persist the stable reference.
const library = JSON.parse(
  document.querySelector('[data-images]')?.dataset.images || '{}',
)
export const AssetImage = Image.extend({
  renderHTML({ HTMLAttributes }) {
    const attrs = { ...HTMLAttributes }
    if (library[attrs.src]?.url) attrs.src = library[attrs.src].url
    return ['img', attrs]
  },
})

export function chooseImage(editor) {
  const dialog = document.createElement('dialog')
  dialog.className = 'image-picker'
  dialog.innerHTML = `<form class="panel" method="dialog">
    <strong>Insert image</strong>
    <input class="control" type="search" placeholder="Search recent images…">
    <div class="image-list"></div>
    <label>URL or container reference<input class="control" name="src" required placeholder="https://…"></label>
    <label>Alternative text<input class="control" name="alt"></label>
    <button class="primary">Insert</button> <button class="secondary" type="button">Cancel</button>
  </form>`
  document.body.append(dialog)
  const form = dialog.firstElementChild
  const grid = dialog.querySelector('.image-list')
  const search = form.querySelector('input')
  form.querySelector('.secondary').onclick = () => dialog.close()
  const entries = Object.entries(library)
  if (!entries.length) search.hidden = grid.hidden = true
  for (const [ref, item] of entries) {
    const tile = document.createElement('button')
    tile.type = 'button'
    tile.title = ref
    const thumb = document.createElement('img')
    thumb.src = item.url
    thumb.alt = item.alt
    tile.append(thumb, ref.split('/').pop())
    tile.onclick = () => {
      form.elements.src.value = ref
      form.elements.alt.value = item.alt
      form.elements.alt.focus()
    }
    grid.append(tile)
  }
  search.oninput = () => {
    for (const tile of grid.children)
      tile.hidden = !tile.title
        .toLowerCase()
        .includes(search.value.toLowerCase())
  }
  form.onsubmit = (e) => {
    e.preventDefault()
    const src = form.elements.src.value.trim()
    if (!src) return
    const alt = form.elements.alt.value
    dialog.close()
    editor.chain().focus().setImage({ src, alt }).run()
  }
  dialog.onclose = () => dialog.remove()
  dialog.showModal()
}
