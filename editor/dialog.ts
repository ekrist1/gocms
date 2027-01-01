interface Question {
  title: string
  description?: string
  action: string
  destructive?: boolean
}
interface TextQuestion extends Question {
  /** Asks for text instead of a confirmation. */
  label: string
  value?: string
  /** Returns what is wrong with the text, if anything. */
  validate?: (text: string) => string
}
export interface FormField {
  name: string
  label: string
  value?: string | boolean | null
  help?: string
  placeholder?: string
  required?: boolean
  /** Shows a switch. */
  toggle?: boolean
  /** Shows a list of values and labels. */
  options?: [string, string][]
  validate?: (text: string) => string
}

// Native modal semantics give us focus trapping, Escape and focus return.
// Resolves to the text, true if the question has no label, or null if cancelled.
export function ask(question: TextQuestion): Promise<string | null>
export function ask(question: Question): Promise<true | null>
export function ask({
  title,
  description = '',
  label,
  value = '',
  action,
  destructive = false,
  validate,
}: Question & Partial<TextQuestion>): Promise<any> {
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
    const find = <T extends HTMLElement>(selector: string) =>
      dialog.querySelector<T>(selector)!
    find('cms-icon').setAttribute(
      'name',
      destructive ? 'CircleAlert' : 'SquarePen',
    )
    find('h2').textContent = title
    find('#ask-description').textContent = description
    find('label').hidden = !label
    find('label span').textContent = label || ''
    const input = find<HTMLInputElement>('input')
    input.value = value
    const submit = find('[type=submit]')
    submit.textContent = action
    if (destructive) submit.classList.add('danger')
    let result: string | true | null = null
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
      .querySelectorAll<HTMLButtonElement>('[type=button]')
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

// A dialog with several fields. Resolves to their values by name, or null.
export function askForm<T extends object>({
  title,
  icon = 'SquarePen',
  fields,
  action,
}: {
  title: string
  icon?: string
  fields: FormField[]
  action: string
}): Promise<T | null> {
  return new Promise((resolve) => {
    const dialog = document.createElement('dialog')
    dialog.className = 'cp-modal'
    dialog.setAttribute('aria-label', title)
    dialog.innerHTML = `<form>
      <header><cms-icon></cms-icon><h2></h2><button type="button" class="icon-action" aria-label="Close"><cms-icon name="X"></cms-icon></button></header>
      <div class="modal-body"></div>
      <footer><button type="button" class="secondary">Cancel</button><button type="submit" class="primary"></button></footer>
    </form>`
    const form = dialog.querySelector('form')!
    form.querySelector('cms-icon')!.setAttribute('name', icon)
    form.querySelector('h2')!.textContent = title
    form.querySelector('[type=submit]')!.textContent = action
    const inputs: Record<string, HTMLInputElement | HTMLSelectElement> = {}
    for (const f of fields) {
      const label = document.createElement('label')
      if (f.toggle) {
        const input = document.createElement('input')
        inputs[f.name] = input
        input.type = 'checkbox'
        input.className = 'switch'
        input.checked = !!f.value
        label.className = 'toggle-label'
        label.append(input, f.label)
      } else {
        const input = document.createElement(f.options ? 'select' : 'input')
        inputs[f.name] = input
        input.className = 'control'
        if (input instanceof HTMLSelectElement)
          for (const [value, text] of f.options || [])
            input.add(new Option(text, value))
        else if (f.placeholder) input.placeholder = f.placeholder
        input.value = String(f.value ?? '')
        input.required = !!f.required
        input.autocomplete = 'off'
        label.append(f.label, input)
      }
      if (f.help) {
        const help = document.createElement('small')
        help.className = 'hint'
        help.textContent = f.help
        label.append(help)
      }
      form.querySelector('.modal-body')!.append(label)
    }
    let result: T | null = null
    form.onsubmit = (e) => {
      e.preventDefault()
      const values: Record<string, string | boolean> = {}
      for (const f of fields) {
        const input = inputs[f.name]
        const error = f.validate?.(input.value.trim())
        if (error) {
          input.setCustomValidity(error)
          input.reportValidity()
          input.oninput = () => input.setCustomValidity('')
          return
        }
        values[f.name] =
          f.toggle && input instanceof HTMLInputElement
            ? input.checked
            : input.value.trim()
      }
      result = values as T
      dialog.close()
    }
    dialog
      .querySelectorAll<HTMLButtonElement>('[type=button]')
      .forEach((b) => (b.onclick = () => dialog.close()))
    dialog.onclose = () => {
      dialog.remove()
      resolve(result)
    }
    document.body.append(dialog)
    dialog.showModal()
    Object.values(inputs)[0]?.focus()
  })
}
