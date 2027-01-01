// Native modal semantics give us focus trapping, Escape and focus return.
export function ask({
  title,
  description = '',
  label,
  value = '',
  action,
  destructive = false,
  validate,
}) {
  return new Promise((resolve) => {
    const dialog = document.createElement('dialog')
    dialog.className = 'cp-modal'
    dialog.setAttribute('aria-labelledby', 'ask-title')
    dialog.setAttribute('aria-describedby', 'ask-description')
    dialog.innerHTML = `<form>
      <header><cms-icon></cms-icon><h2 id="ask-title"></h2><button type="button" class="icon-action" aria-label="Close"><cms-icon name="X"></cms-icon></button></header>
      <div class="modal-body"><p id="ask-description"></p>
      <label><span></span><input class="control" autocomplete="off"></label>
      <p role="alert" class="field-error"></p></div>
      <footer><button type="button" class="secondary">Cancel</button><button type="submit" class="primary"></button></footer>
    </form>`
    const find = (selector) => dialog.querySelector(selector)
    find('cms-icon').setAttribute(
      'name',
      destructive ? 'CircleAlert' : 'SquarePen',
    )
    find('h2').textContent = title
    find('#ask-description').textContent = description
    find('label').hidden = !label
    find('label span').textContent = label || ''
    const input = find('input')
    input.value = value
    const submit = find('[type=submit]')
    submit.textContent = action
    if (destructive) submit.classList.add('danger')
    let result = null
    find('form').onsubmit = (e) => {
      e.preventDefault()
      const error = validate?.(input.value.trim())
      if (error) {
        find('[role=alert]').textContent = error
        input.focus()
        return
      }
      result = label ? input.value.trim() : true
      dialog.close()
    }
    dialog
      .querySelectorAll('[type=button]')
      .forEach((b) => (b.onclick = () => dialog.close()))
    dialog.onclose = () => {
      dialog.remove()
      resolve(result)
    }
    document.body.append(dialog)
    dialog.showModal()
    if (label) {
      input.focus()
      input.select()
    } else find('footer button').focus()
  })
}
