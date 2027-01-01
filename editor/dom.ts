// Small helpers for building elements without a template.
export function element<K extends keyof HTMLElementTagNameMap>(
  parent: Element | null,
  tag: K,
  text?: string | null,
  cls?: string,
) {
  const el = document.createElement(tag)
  if (text) el.textContent = text
  if (cls) el.className = cls
  parent?.append(el)
  return el
}
export function icon(name: string) {
  const el = document.createElement('cms-icon')
  el.setAttribute('name', name)
  return el
}
export function button(
  parent: Element | null,
  label: string,
  title: string,
  action: () => unknown,
  iconName?: string,
) {
  const btn = element(parent, 'button', iconName ? '' : label)
  btn.type = 'button'
  btn.title = title
  if (iconName) {
    btn.append(icon(iconName))
    btn.setAttribute('aria-label', title)
  }
  // Keep the selection in the editor.
  btn.onmousedown = (e) => e.preventDefault()
  btn.onclick = action
  return btn
}

export const newID = () =>
  crypto.randomUUID?.() ||
  'set_' + crypto.getRandomValues(new Uint32Array(2)).join('_')
