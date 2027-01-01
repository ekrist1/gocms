// Run before styles load so an explicit choice is applied on first paint.
;(() => {
  const root = document.documentElement
  const key = 'gocms.theme'
  function apply(value) {
    root.dataset.theme = ['light', 'dark'].includes(value) ? value : 'system'
    document
      .querySelector('[data-preview]')
      ?.dispatchEvent(new Event('cms-theme'))
  }
  try {
    apply(localStorage.getItem(key))
  } catch {
    apply('system')
  }
  document.addEventListener('DOMContentLoaded', () => {
    const picker = document.querySelector('[data-theme-picker]')
    if (!picker) return
    picker.value = root.dataset.theme
    picker.onchange = () => {
      apply(picker.value)
      try {
        localStorage.setItem(key, picker.value)
      } catch {}
    }
  })
})()
