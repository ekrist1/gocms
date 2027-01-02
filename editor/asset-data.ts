// An asset as the control panel's JSON endpoints describe it.
export interface Asset {
  id: number
  ref: string
  path: string
  folder: string
  name: string
  stem: string
  ext: string
  mime: string
  size: number
  width: number | null
  height: number | null
  title: string
  alt: string
  focus: string
  url: string
  /** Smaller versions for the panel, or the same as url. */
  thumb: string
  preview: string
  image: boolean
  modified: string
}
export interface ContainerSettings {
  root?: string
  /** Who can open the files, separated by commas. Empty means everyone. */
  access?: string
  allow_uploads: boolean
  allow_downloading: boolean
  allow_renaming: boolean
  allow_moving: boolean
  create_folders: boolean
}
export interface Container {
  handle: string
  title: string
  disk: string
  count: number
  settings: ContainerSettings
}
export interface Listing {
  containers: Container[]
  container: string
  folder: string
  folders: string[]
  assets: Asset[]
  total: number
  page: number
  pages: number
  maxUpload: number
  can: Partial<Record<'upload' | 'edit' | 'delete' | 'configure', boolean>>
}
export interface Usage {
  kind: 'entry' | 'term' | 'global'
  collection: string
  id: string
  title: string
}

// Assets that the current document refers to, keyed by "container::path".
let library: Record<string, Asset>
export function loadLibrary(page: Document) {
  library = JSON.parse(
    page.querySelector<HTMLElement>('[data-library]')?.dataset.library || '{}',
  )
}
loadLibrary(document)
export function remember(items: Asset[]) {
  for (const item of items) library[item.ref] = item
  return items
}
// Statamic documents write "asset::container::path" in rich text images.
export const lookup = (ref: unknown): Asset | undefined =>
  library[String(ref ?? '').replace(/^asset::(?=.+::)/, '')]

export function size(bytes: number) {
  if (bytes < 1000) return bytes + ' B'
  const [unit, scale] = bytes < 1e6 ? ['KB', 1e3] : ['MB', 1e6]
  const n = bytes / Number(scale)
  return n.toFixed(n < 10 ? 1 : 0) + ' ' + unit
}
export const dimensions = (item: Asset) =>
  item.width ? item.width + '×' + item.height : ''
export const details = (item: Asset) =>
  [dimensions(item), size(item.size)].filter(Boolean).join(' · ')
export function position(focus?: string) {
  const [x, y] = String(focus || '').split('-')
  return x && y ? x + '% ' + y + '%' : '50% 50%'
}
export const fileIcon = (item: Asset) =>
  item.mime.startsWith('video/')
    ? 'Video'
    : item.mime.startsWith('audio/')
      ? 'Music'
      : /pdf|text|document/.test(item.mime)
        ? 'FileText'
        : 'File'
