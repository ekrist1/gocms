// The form control for a rating field. GoCMS sets "config" and "value" before
// it adds the element to the page, and listens for "cms-change".
customElements.define(
  'rating-field',
  class extends HTMLElement {
    #value = null

    get value() {
      return this.#value
    }
    set value(value) {
      this.#value = value
      if (this.isConnected) this.#draw()
    }

    connectedCallback() {
      this.setAttribute('role', 'group')
      this.style.display = 'flex'
      this.replaceChildren() // it may be moved on the page
      for (let n = 1; n <= this.config.stars; n++) {
        const star = document.createElement('button')
        star.type = 'button'
        star.style.fontSize = '24px'
        star.setAttribute('aria-label', `${n} of ${this.config.stars}`)
        // Choosing the same number again clears the rating.
        star.onclick = () => this.#choose(n === this.#value ? null : n)
        this.append(star)
      }
      this.#draw()
    }

    #choose(value) {
      this.value = value
      this.dispatchEvent(new CustomEvent('cms-change', { detail: value }))
    }
    #draw() {
      for (const [i, star] of [...this.children].entries()) {
        star.textContent = i < (this.#value ?? 0) ? '★' : '☆'
        star.setAttribute('aria-pressed', String(i + 1 === this.#value))
      }
    }
  },
)
