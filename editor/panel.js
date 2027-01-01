import { ask } from './dialog.js'
import {
  createElement,
  PanelLeft,
  House,
  Layers,
  Tags,
  Images,
  Globe,
  PanelsTopLeft,
  Columns3,
  ListTree,
  ArrowRightLeft,
  Users,
  Search,
  ExternalLink,
  LogOut,
  Settings,
  Plus,
  ArrowLeft,
  FileText,
  Pencil,
  Copy,
  Trash2,
  GripVertical,
  ChevronRight,
  ChevronDown,
  CodeXml,
  Type,
  AlignLeft,
  Calendar,
  Link2,
  ArrowUp,
  ArrowDown,
  Check,
  X,
  Monitor,
  SlidersHorizontal,
  SquarePen,
  CircleAlert,
  Folder,
  ToggleLeft,
  Hash,
  ListChecks,
  CornerDownLeft,
  SunMoon,
} from 'lucide'

const icons = {
  PanelLeft,
  House,
  Layers,
  Tags,
  Images,
  Globe,
  PanelsTopLeft,
  Columns3,
  ListTree,
  ArrowRightLeft,
  Users,
  Search,
  ExternalLink,
  LogOut,
  Settings,
  Plus,
  ArrowLeft,
  FileText,
  Pencil,
  Copy,
  Trash2,
  GripVertical,
  ChevronRight,
  ChevronDown,
  CodeXml,
  Type,
  AlignLeft,
  Calendar,
  Link2,
  ArrowUp,
  ArrowDown,
  Check,
  X,
  Monitor,
  SlidersHorizontal,
  SquarePen,
  CircleAlert,
  Folder,
  ToggleLeft,
  Hash,
  ListChecks,
  CornerDownLeft,
  SunMoon,
}

class PanelIcon extends HTMLElement {
  static observedAttributes = ['name']
  attributeChangedCallback() {
    const name = this.getAttribute('name')
    this.replaceChildren(
      createElement(Object.hasOwn(icons, name) ? icons[name] : FileText),
    )
    this.setAttribute('aria-hidden', 'true')
  }
}
customElements.define('cms-icon', PanelIcon)

document.addEventListener('submit', async (event) => {
  const form = event.target
  if (!form.matches('form[data-confirm]')) return
  event.preventDefault()
  const ok = await ask({
    title: form.dataset.confirm,
    description: 'This action cannot be undone.',
    action: 'Delete',
    destructive: true,
  })
  if (ok && form.isConnected) HTMLFormElement.prototype.submit.call(form)
})

// Page refreshes and tab closure remain subject to the browser's beforeunload
// rules. Use the panel's own confirmation for navigation within the CMS.
document.addEventListener('click', async (event) => {
  const link = event.target.closest('a[href]')
  if (
    !link ||
    link.target ||
    link.hasAttribute('download') ||
    event.defaultPrevented ||
    event.button ||
    event.ctrlKey ||
    event.metaKey ||
    event.shiftKey ||
    event.altKey
  )
    return
  const editor = document.querySelector('[data-dirty="true"]')
  if (!editor || link.origin !== location.origin) return
  event.preventDefault()
  if (
    await ask({
      title: 'Discard changes?',
      description: 'Your unsaved edits will be lost if you leave this page.',
      action: 'Discard and leave',
      destructive: true,
    })
  ) {
    editor.dispatchEvent(new Event('discard'))
    location.assign(link.href)
  }
})
