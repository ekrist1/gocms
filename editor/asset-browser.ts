import { html, nothing, render, type PropertyValues } from 'lit'
import { customElement, property, state } from 'lit/decorators.js'
import { ifDefined } from 'lit/directives/if-defined.js'
import { live } from 'lit/directives/live.js'
import { repeat } from 'lit/directives/repeat.js'
import { styleMap } from 'lit/directives/style-map.js'
import { assetView } from './page-state.ts'
import { pushAddress } from './navigation.ts'
import { request, upload } from './api.ts'
import {
  details,
  dimensions,
  fileIcon,
  position,
  remember,
  size,
  type Asset,
  type Container,
  type Listing,
  type Usage,
} from './asset-data.ts'
import { ask, askForm } from './dialog.ts'
import { PanelElement, message, openDialog } from './element.ts'

interface Job {
  id: number
  name: string
  progress: number
  error: string
}
let jobs = 0

const hasFiles = (event: DragEvent) =>
  !!event.dataTransfer?.types.includes('Files')

/**
 * Lists, uploads and organises assets.
 *
 * @fires loaded - A Listing, each time a folder has been read.
 * @fires picked - The selected assets, each time the selection changes.
 * @fires chosen - The selected assets, when one is double-clicked in a picker.
 */
@customElement('cms-asset-browser')
export class AssetBrowser extends PanelElement {
  /** Choose assets instead of managing them. */
  @property({ type: Boolean }) pick = false
  /** The most assets to choose. 0 means any number. */
  @property({ type: Number }) max = 0
  /** Set to "image" to show images only. */
  @property() type = ''
  /** Show this container only. */
  @property() container = ''

  @state() private listing: Listing = {
    containers: [],
    container: '',
    folder: '',
    folders: [],
    assets: [],
    total: 0,
    page: 1,
    pages: 1,
    maxUpload: 0,
    can: {},
  }
  @state() private query = ''
  @state() private sort = 'name'
  @state() private view = localStorage.getItem('gocms.assets') || 'grid'
  @state() private picked: Asset[] = []
  @state() private uploads: Job[] = []
  @state() private dragging = false
  @state() private loading = true
  @state() private error = ''
  @state() private detail: Asset | null = null
  @state() private detailError = ''
  @state() private usage: Usage[] | null = null
  @state() private saving = false

  // Where the browser is going. The listing tells where it is.
  private target = { container: '', folder: '', page: 1 }
  private moving: number[] = []
  private depth = 0
  private latest = 0
  private timer = 0

  override connectedCallback() {
    super.connectedCallback()
    this.target.container = this.container
    if (this.pick) void this.load()
    else {
      addEventListener('popstate', this.readAddress)
      this.readAddress()
    }
  }
  override disconnectedCallback() {
    super.disconnectedCallback()
    removeEventListener('popstate', this.readAddress)
    clearTimeout(this.timer)
  }
  protected override updated(changed: PropertyValues) {
    if (changed.has('picked')) this.emit('picked', this.picked)
  }
  private emit(name: string, detail: unknown) {
    this.dispatchEvent(new CustomEvent(name, { detail }))
  }
  get viewState() {
    return { page: this.target.page, query: this.query, sort: this.sort }
  }
  private readAddress = () => {
    clearTimeout(this.timer)
    const view = assetView()
    const url = new URLSearchParams(location.search)
    this.target = {
      container: url.get('container') || this.container,
      folder: url.get('folder') || '',
      page: view?.page ?? 1,
    }
    this.picked = []
    this.query = view?.query ?? url.get('q') ?? ''
    this.sort = view?.sort ?? 'name'
    const main = this.closest('main')
    if (main) main.scrollTop = 0
    const request = this.load()
    const id = this.latest
    if (main && view)
      void request.then(async () => {
        await this.updateComplete
        if (this.isConnected && this.latest === id) main.scrollTop = view.top
      })
  }

  private get current(): Container | undefined {
    const { containers, container } = this.listing
    return containers.find((c) => c.handle === container)
  }
  private get allows() {
    return this.current?.settings
  }
  private get subfolders() {
    const { folder, folders } = this.listing
    const prefix = folder ? folder + '/' : ''
    return folders
      .filter(
        (f) => f.startsWith(prefix) && !f.slice(prefix.length).includes('/'),
      )
      .map((path) => ({ path, name: path.slice(prefix.length) }))
  }

  /** Reads the current folder again. */
  async load(): Promise<void> {
    const id = ++this.latest
    this.loading = true
    const query = new URLSearchParams({
      container: this.target.container,
      folder: this.target.folder,
      page: String(this.target.page),
      q: this.query,
      sort: this.sort,
      type: this.type,
    })
    try {
      const data = await request<Listing>('/assets/browse?' + query)
      if (id !== this.latest) return
      this.error = ''
      // Deleting the last file on a page leaves that page empty.
      if (data.page > data.pages) {
        this.target.page = data.pages
        return await this.load()
      }
      this.listing = data
      this.target = {
        container: data.container,
        folder: data.folder,
        page: data.page,
      }
      this.emit('loaded', data)
    } catch (e) {
      if (id === this.latest) this.error = message(e)
    } finally {
      if (id === this.latest) this.loading = false
    }
  }
  private go(container: string, folder: string) {
    if (!this.pick || container !== this.listing.container) this.picked = []
    clearTimeout(this.timer)
    if (!this.pick) {
      pushAddress('?' + new URLSearchParams({ container, folder }))
      const main = this.closest('main')
      if (main) main.scrollTop = 0
    }
    this.target = { container, folder, page: 1 }
    this.query = ''
    return this.load()
  }
  private turn(page: number) {
    this.target.page = page
    void this.load()
  }
  private search(text: string) {
    this.query = text
    clearTimeout(this.timer)
    this.timer = window.setTimeout(() => this.turn(1), 250)
  }
  private layout(view: string) {
    this.view = view
    localStorage.setItem('gocms.assets', view)
  }
  private isPicked = (item: Asset) => this.picked.some((p) => p.id === item.id)
  private toggle(item: Asset) {
    if (this.isPicked(item))
      this.picked = this.picked.filter((p) => p.id !== item.id)
    else if (this.pick && this.max === 1) this.picked = [item]
    else if (!this.max || this.picked.length < this.max)
      this.picked = [...this.picked, item]
    // A checkbox that the limit keeps unchecked must be drawn again.
    this.requestUpdate()
  }

  private async act<T>(path: string, body: object): Promise<T | undefined> {
    try {
      const result = await request<T>(path, body)
      await this.load()
      return result
    } catch (e) {
      await this.load()
      this.error = message(e)
      return undefined
    }
  }
  private async add(files: Iterable<File> | null | undefined) {
    const list = [...(files || [])]
    const { can, maxUpload } = this.listing
    if (!list.length || !can.upload) return
    const queue = list.map((file) => ({
      file,
      job: { id: ++jobs, name: file.name, progress: 0, error: '' },
    }))
    this.uploads = [
      ...this.uploads.filter((job) => !job.error),
      ...queue.map((q) => q.job),
    ]
    const target = {
      container: this.listing.container,
      folder: this.listing.folder,
    }
    const added: Asset[] = []
    const worker = async () => {
      for (let next; (next = queue.shift()); ) {
        const { file, job } = next
        try {
          if (maxUpload && file.size > maxUpload)
            throw Error('Larger than the ' + size(maxUpload) + ' limit')
          added.push(
            await upload(file, target, (n) => {
              job.progress = n
              this.requestUpdate()
            }),
          )
          this.dismiss(job)
        } catch (e) {
          job.error = message(e)
          this.requestUpdate()
        }
      }
    }
    await Promise.all([worker(), worker(), worker()])
    await this.load()
    if (this.pick)
      for (const item of added)
        if (this.type !== 'image' || item.image) this.toggle(item)
  }
  private dismiss(job: Job) {
    this.uploads = this.uploads.filter((j) => j.id !== job.id)
  }

  private async newFolder() {
    const { container, folder } = this.listing
    const name = await ask({
      title: 'New folder',
      label: 'Folder name',
      description: 'Created in ' + (folder || this.current?.title) + '.',
      action: 'Create folder',
      validate: (v) => (v ? '' : 'Enter a name.'),
    })
    if (name) await this.act('/asset-folders', { container, parent: folder, name })
  }
  private folderOptions(skip?: string): [string, string][] {
    return [
      ['', this.current?.title + ' (top level)'],
      ...this.listing.folders
        .filter((f) => !skip || (f !== skip && !f.startsWith(skip + '/')))
        .map((f): [string, string] => [f, f]),
    ]
  }
  private async editFolder() {
    const { container, folder } = this.listing
    const parts = folder.split('/')
    const name = parts.pop()
    const values = await askForm<{ name: string; parent: string }>({
      title: 'Rename or move folder',
      icon: 'Folder',
      action: 'Save',
      fields: [
        { name: 'name', label: 'Name', value: name, required: true },
        {
          name: 'parent',
          label: 'Location',
          value: parts.join('/'),
          options: this.folderOptions(folder),
          help: 'Content that uses these files is updated.',
        },
      ],
    })
    if (!values) return
    const moved = await this.act<{ folder: string }>('/asset-folders/move', {
      container,
      folder,
      ...values,
    })
    if (moved) await this.go(container, moved.folder)
  }
  private async deleteFolder() {
    const { container, folder } = this.listing
    const ok = await ask({
      title: 'Delete “' + folder.split('/').pop() + '”?',
      description:
        'This deletes every file and folder inside it. Content that uses those files will show missing assets.',
      action: 'Delete folder',
      destructive: true,
    })
    if (!ok) return
    const gone = await this.act('/asset-folders/delete', { container, folder })
    if (gone) await this.go(container, folder.split('/').slice(0, -1).join('/'))
  }
  private async moveTo(ids: number[], folder: string) {
    const { container } = this.listing
    if (await this.act('/assets/move', { container, ids, folder }))
      this.picked = []
  }
  private async movePicked() {
    const values = await askForm<{ folder: string }>({
      title: 'Move ' + this.picked.length + ' assets',
      icon: 'FolderInput',
      action: 'Move',
      fields: [
        {
          name: 'folder',
          label: 'Folder',
          value: this.listing.folder,
          options: this.folderOptions(),
          help: 'Content that uses these files is updated.',
        },
      ],
    })
    if (values)
      await this.moveTo(
        this.picked.map((p) => p.id),
        values.folder,
      )
  }
  private async deletePicked() {
    const n = this.picked.length
    const ok = await ask({
      title: 'Delete ' + n + (n === 1 ? ' asset?' : ' assets?'),
      description:
        'The files are removed from storage. Content that uses them will show missing assets.',
      action: 'Delete',
      destructive: true,
    })
    if (!ok) return
    const gone = await this.act('/assets/delete', {
      container: this.listing.container,
      ids: this.picked.map((p) => p.id),
    })
    if (gone) this.picked = []
  }

  private async open(item: Asset) {
    this.detail = { ...item }
    this.detailError = ''
    this.usage = null
    await openDialog(this, '.asset-detail')
    try {
      const usage = await request<Usage[]>('/assets/' + item.id + '/usage')
      if (this.detail?.id === item.id) this.usage = usage
    } catch (e) {
      this.detailError = message(e)
    }
  }
  private closeDetail = () =>
    this.find<HTMLDialogElement>('.asset-detail').close()
  private edit(values: Partial<Asset>) {
    if (this.detail) this.detail = { ...this.detail, ...values }
  }
  private setFocus(event: MouseEvent) {
    // A keyboard click has no position.
    if (!event.detail) return
    const box = (event.currentTarget as Element).getBoundingClientRect()
    const at = (n: number, start: number, length: number) =>
      Math.min(100, Math.max(0, Math.round(((n - start) / length) * 100)))
    const x = at(event.clientX, box.left, box.width)
    const y = at(event.clientY, box.top, box.height)
    this.edit({ focus: x + '-' + y + '-1' })
  }
  private async save(event: Event) {
    event.preventDefault()
    if (!this.detail) return
    this.saving = true
    try {
      const { id, stem: name, title, alt, focus } = this.detail
      await request('/assets/' + id, { name, title, alt, focus })
      this.closeDetail()
      await this.load()
    } catch (e) {
      this.detailError = message(e)
    } finally {
      this.saving = false
    }
  }
  private async deleteDetail() {
    if (!this.detail) return
    const { id, name } = this.detail
    const n = this.usage?.length
    const ok = await ask({
      title: 'Delete “' + name + '”?',
      description: n
        ? 'It’s used in ' +
          n +
          (n === 1 ? ' place' : ' places') +
          ', which will show a missing asset.'
        : 'The file is removed from storage.',
      action: 'Delete',
      destructive: true,
    })
    if (!ok) return
    this.closeDetail()
    await this.act('/assets/delete', {
      container: this.listing.container,
      ids: [id],
    })
  }

  private dragEnter = (e: DragEvent) => {
    e.preventDefault()
    if (!hasFiles(e)) return
    this.depth++
    this.dragging = true
  }
  private dragLeave = () => {
    if (--this.depth > 0) return
    this.depth = 0
    this.dragging = false
  }
  private drop = (e: DragEvent) => {
    e.preventDefault()
    this.depth = 0
    this.dragging = false
    void this.add(e.dataTransfer?.files)
  }

  protected override render() {
    const { pages, page } = this.listing
    return html`<div
      class="asset-browser ${this.dragging ? 'dragging' : ''}"
      @dragenter=${this.dragEnter}
      @dragover=${(e: DragEvent) => e.preventDefault()}
      @dragleave=${this.dragLeave}
      @drop=${this.drop}
    >
      ${this.toolbar()} ${this.path()} ${this.bulk()} ${this.progress()}
      ${this.error
        ? html`<p class="notice failure" role="alert">
            <cms-icon name="CircleAlert"></cms-icon><span>${this.error}</span>
          </p>`
        : nothing}
      <div class="asset-scroll" aria-busy=${this.loading ? 'true' : 'false'}>
        ${this.folders()}
        <div class=${this.view === 'grid' ? 'asset-grid' : 'asset-list'}>
          ${repeat(
            this.listing.assets,
            (item) => item.id,
            (item) => this.tile(item),
          )}
        </div>
        ${this.empty()}
        ${pages > 1
          ? html`<div class="pager">
              <button
                type="button"
                class="secondary"
                ?disabled=${page < 2}
                @click=${() => this.turn(page - 1)}
              >
                <cms-icon name="ChevronLeft"></cms-icon>Previous
              </button>
              <span class="hint">Page ${page} of ${pages}</span>
              <button
                type="button"
                class="secondary"
                ?disabled=${page >= pages}
                @click=${() => this.turn(page + 1)}
              >
                Next<cms-icon name="ChevronRight"></cms-icon>
              </button>
            </div>`
          : nothing}
      </div>
      ${this.dragging
        ? html`<div class="drop-cover">
            <cms-icon name="Upload"></cms-icon
            ><span
              >Drop to upload to
              ${this.listing.folder || this.current?.title}</span
            >
          </div>`
        : nothing}
      <dialog
        class="cp-modal asset-detail"
        aria-label="Asset details"
        @close=${() => (this.detail = null)}
      >
        ${this.detail ? this.detailForm(this.detail) : nothing}
      </dialog>
    </div>`
  }

  private toolbar() {
    const { containers, container, can } = this.listing
    const layoutButton = (view: string, title: string, icon: string) =>
      html`<button
        type="button"
        title=${title}
        aria-pressed=${this.view === view ? 'true' : 'false'}
        @click=${() => this.layout(view)}
      >
        <cms-icon name=${icon}></cms-icon>
      </button>`
    return html`<div class="asset-tools">
      ${containers.length > 1 && !this.container
        ? html`<label class="container-picker"
            ><cms-icon name="HardDrive"></cms-icon>
            <select
              aria-label="Container"
              @change=${(e: Event) =>
                this.go((e.target as HTMLSelectElement).value, '')}
            >
              ${containers.map(
                (c) =>
                  html`<option
                    value=${c.handle}
                    .selected=${live(c.handle === container)}
                  >
                    ${c.title}
                  </option>`,
              )}
            </select></label
          >`
        : nothing}
      <label class="search-box"
        ><cms-icon name="Search"></cms-icon
        ><input
          type="search"
          placeholder="Search ${this.current?.title || 'assets'}"
          aria-label="Search assets"
          .value=${live(this.query)}
          @input=${(e: Event) =>
            this.search((e.target as HTMLInputElement).value)}
          @keydown=${(e: KeyboardEvent) => {
            if (e.key === 'Enter') e.preventDefault()
          }}
      /></label>
      <select
        class="control"
        aria-label="Sort"
        .value=${live(this.sort)}
        @change=${(e: Event) => {
          this.sort = (e.target as HTMLSelectElement).value
          this.turn(1)
        }}
      >
        <option value="name">Name</option>
        <option value="newest">Newest</option>
        <option value="size">Largest</option>
      </select>
      <div class="segmented" role="group" aria-label="Layout">
        ${layoutButton('grid', 'Grid', 'LayoutGrid')}
        ${layoutButton('list', 'List', 'List')}
      </div>
      ${can.upload && this.allows?.create_folders && !this.query
        ? html`<button
            type="button"
            class="secondary"
            @click=${() => this.newFolder()}
          >
            <cms-icon name="FolderPlus"></cms-icon>New folder
          </button>`
        : nothing}
      ${can.upload && this.allows?.allow_uploads
        ? html`<button
              type="button"
              class=${this.pick ? 'secondary' : 'primary'}
              @click=${() =>
                this.find<HTMLInputElement>('.asset-tools [type=file]').click()}
            >
              <cms-icon name="Upload"></cms-icon>Upload</button
            ><input
              type="file"
              hidden
              multiple
              accept=${ifDefined(this.type === 'image' ? 'image/*' : undefined)}
              @change=${(e: Event) => {
                const input = e.target as HTMLInputElement
                void this.add(input.files)
                input.value = ''
              }}
            />`
        : nothing}
    </div>`
  }

  private path() {
    const { container, folder, total, can } = this.listing
    const step = (path: string, name: string) =>
      html`<button
        type="button"
        aria-current=${ifDefined(
          path === folder && !this.query ? 'page' : undefined,
        )}
        @click=${() => this.go(container, path)}
      >
        ${name}
      </button>`
    const parts = folder ? folder.split('/') : []
    return html`<div class="asset-path">
      <nav aria-label="Folders">
        ${step('', this.current?.title || '')}
        ${this.query
          ? html`<span class="hint">Results in every folder</span>`
          : parts.map(
              (name, i) =>
                html`<span
                  ><cms-icon name="ChevronRight"></cms-icon>${step(
                    parts.slice(0, i + 1).join('/'),
                    name,
                  )}</span
                >`,
            )}
      </nav>
      ${folder && !this.query && !this.pick
        ? html`<div class="row-actions">
            ${can.edit &&
            (this.allows?.allow_renaming || this.allows?.allow_moving)
              ? html`<button
                  type="button"
                  class="icon-action"
                  title="Rename or move folder"
                  @click=${() => this.editFolder()}
                >
                  <cms-icon name="Pencil"></cms-icon>
                </button>`
              : nothing}
            ${can.delete
              ? html`<button
                  type="button"
                  class="icon-action destructive"
                  title="Delete folder"
                  @click=${() => this.deleteFolder()}
                >
                  <cms-icon name="Trash2"></cms-icon>
                </button>`
              : nothing}
          </div>`
        : nothing}
      <span class="hint">${total} ${total === 1 ? 'file' : 'files'}</span>
    </div>`
  }

  private bulk() {
    if (!this.picked.length || this.pick) return nothing
    const { can } = this.listing
    return html`<div class="bulk-bar">
      <strong>${this.picked.length} selected</strong>
      ${can.edit && this.allows?.allow_moving
        ? html`<button
            type="button"
            class="secondary"
            @click=${() => this.movePicked()}
          >
            <cms-icon name="FolderInput"></cms-icon>Move
          </button>`
        : nothing}
      ${can.delete
        ? html`<button
            type="button"
            class="secondary"
            @click=${() => this.deletePicked()}
          >
            <cms-icon name="Trash2"></cms-icon>Delete
          </button>`
        : nothing}
      <button
        type="button"
        class="icon-action"
        title="Clear selection"
        @click=${() => (this.picked = [])}
      >
        <cms-icon name="X"></cms-icon>
      </button>
    </div>`
  }

  private progress() {
    return html`<ul
      class="upload-list"
      aria-live="polite"
      ?hidden=${!this.uploads.length}
    >
      ${repeat(
        this.uploads,
        (job) => job.id,
        (job) =>
          html`<li class=${job.error ? 'failed' : ''}>
            <span>${job.name}</span>
            ${job.error
              ? html`<small>${job.error}</small
                  ><button
                    type="button"
                    class="icon-action"
                    title="Dismiss"
                    @click=${() => this.dismiss(job)}
                  >
                    <cms-icon name="X"></cms-icon>
                  </button>`
              : html`<progress max="100" .value=${job.progress}></progress>`}
          </li>`,
      )}
    </ul>`
  }

  private folders() {
    const list = this.subfolders
    if (!list.length || this.query) return nothing
    const over = (e: Event, on: boolean) =>
      (e.currentTarget as Element).classList.toggle('over', on)
    return html`<div class="folder-grid">
      ${repeat(
        list,
        (child) => child.path,
        (child) =>
          html`<button
            type="button"
            class="folder-tile"
            @click=${() => this.go(this.listing.container, child.path)}
            @dragover=${(e: DragEvent) => {
              e.preventDefault()
              over(e, true)
            }}
            @dragleave=${(e: DragEvent) => over(e, false)}
            @drop=${(e: DragEvent) => {
              over(e, false)
              if (!this.moving.length) return
              e.stopPropagation()
              e.preventDefault()
              void this.moveTo(this.moving, child.path)
            }}
          >
            <cms-icon name="Folder"></cms-icon><span>${child.name}</span>
          </button>`,
      )}
    </div>`
  }

  private tile(item: Asset) {
    const { can } = this.listing
    const picked = this.isPicked(item)
    const movable = !this.pick && can.edit && !!this.allows?.allow_moving
    return html`<div
      class="asset-tile ${picked ? 'picked' : ''}"
      draggable=${movable ? 'true' : 'false'}
      @dragstart=${(e: DragEvent) => {
        this.moving = picked ? this.picked.map((i) => i.id) : [item.id]
        e.dataTransfer?.setData('text/plain', item.ref)
      }}
      @dragend=${() => (this.moving = [])}
    >
      <button
        type="button"
        class="asset-open"
        aria-label="${this.pick ? 'Select' : 'Edit'} ${item.name}"
        aria-pressed=${ifDefined(
          this.pick ? (picked ? 'true' : 'false') : undefined,
        )}
        @click=${() => (this.pick ? this.toggle(item) : this.open(item))}
        @dblclick=${() => {
          if (!this.pick) return
          this.picked = [item]
          this.emit('chosen', [item])
        }}
      >
        <span class="asset-thumb">${thumb(item, true)}</span>
        <span class="asset-name"
          ><span title=${item.path}>${item.name}</span>
          <small
            >${this.query && item.folder
              ? item.folder + ' · '
              : ''}${details(item)}</small
          ></span
        >
      </button>
      ${this.pick || can.edit || can.delete
        ? html`<label class="asset-check"
            ><input
              type="checkbox"
              aria-label="Select ${item.name}"
              .checked=${live(picked)}
              @change=${() => this.toggle(item)}
          /></label>`
        : nothing}
    </div>`
  }

  private empty() {
    if (this.loading || this.listing.assets.length) return nothing
    if (!this.query && this.subfolders.length) return nothing
    const help = this.query
      ? 'Search looks at file names, folders, titles and alternative text.'
      : this.listing.can.upload && this.allows?.allow_uploads
        ? 'Drop files anywhere here, or use Upload.'
        : ''
    return html`<div class="asset-empty">
      <cms-icon name=${this.query ? 'Search' : 'Images'}></cms-icon>
      <strong
        >${this.query
          ? 'No files match your search'
          : 'This folder is empty'}</strong
      >
      <p class="hint">${help}</p>
    </div>`
  }

  private detailForm(item: Asset) {
    const { can } = this.listing
    const locked = !can.edit
    const [left, top] = position(item.focus).split(' ')
    const text =
      (key: 'stem' | 'title' | 'alt') => (e: Event) =>
        this.edit({ [key]: (e.target as HTMLInputElement).value })
    return html`<form @submit=${this.save}>
      <header>
        <cms-icon name=${item.image ? 'Image' : fileIcon(item)}></cms-icon>
        <h2>${item.name}</h2>
        <button
          type="button"
          class="icon-action"
          aria-label="Close"
          @click=${this.closeDetail}
        >
          <cms-icon name="X"></cms-icon>
        </button>
      </header>
      <div class="detail-body">
        <div class="detail-preview">
          ${item.image && item.url
            ? html`<div>
                <button
                  type="button"
                  class="focal"
                  title="Click the most important part of the image"
                  ?disabled=${locked}
                  @click=${this.setFocus}
                >
                  <img src=${item.preview} alt=${item.alt} /><i
                    style=${styleMap({ left, top })}
                  ></i>
                </button>
                <p class="hint">Click the image to set the focal point.</p>
              </div>`
            : html`<div class="asset-thumb">${thumb(item)}</div>`}
        </div>
        <div class="detail-fields">
          <label
            >Filename<span class="with-suffix"
              ><input
                class="control"
                .value=${item.stem}
                ?readonly=${locked || !this.allows?.allow_renaming}
                @input=${text('stem')}
              /><span>${item.ext ? '.' + item.ext : ''}</span></span
            ></label
          >
          <label
            >Title<input
              class="control"
              .value=${item.title}
              ?readonly=${locked}
              @input=${text('title')}
          /></label>
          ${item.image
            ? html`<label
                >Alternative text<textarea
                  class="control"
                  rows="2"
                  .value=${item.alt}
                  ?readonly=${locked}
                  @input=${text('alt')}
                ></textarea
                ><small class="hint"
                  >Describes the image for people who can’t see it.</small
                ></label
              >`
            : nothing}
          <dl>
            <div>
              <dt>Folder</dt>
              <dd>${item.folder || '/'}</dd>
            </div>
            <div>
              <dt>Size</dt>
              <dd>
                ${[size(item.size), dimensions(item)]
                  .filter(Boolean)
                  .join(' · ')}
              </dd>
            </div>
            <div>
              <dt>Type</dt>
              <dd>${item.mime}</dd>
            </div>
            <div>
              <dt>Reference</dt>
              <dd><code>${item.ref}</code></dd>
            </div>
            <div>
              <dt>Used in</dt>
              <dd>
                ${this.usage === null
                  ? 'Checking…'
                  : this.usage.length
                    ? this.usage.map(
                        (u) => html`<a href=${usageLink(u)}>${u.title}</a>`,
                      )
                    : 'No content'}
              </dd>
            </div>
          </dl>
          <p class="field-error" role="alert">${this.detailError}</p>
        </div>
      </div>
      <footer>
        ${can.delete
          ? html`<button
              type="button"
              class="secondary"
              @click=${() => this.deleteDetail()}
            >
              <cms-icon name="Trash2"></cms-icon>Delete
            </button>`
          : nothing}
        ${item.url
          ? html`<a
              class="secondary push"
              target="_blank"
              rel="noopener"
              href=${item.url}
              ><cms-icon name="ExternalLink"></cms-icon>Open</a
            >`
          : nothing}
        ${can.edit
          ? html`<button type="submit" class="primary" ?disabled=${this.saving}>
              Save changes
            </button>`
          : nothing}
      </footer>
    </form>`
  }
}

function thumb(item: Asset, lazy = false) {
  return item.image && item.url
    ? html`<img
        loading=${lazy ? 'lazy' : 'eager'}
        draggable="false"
        src=${item.thumb}
        alt=""
        style=${styleMap({ objectPosition: position(item.focus) })}
      />`
    : html`<span
        ><cms-icon name=${fileIcon(item)}></cms-icon
        ><b>${item.ext || 'file'}</b></span
      >`
}

function usageLink(u: Usage) {
  const cp = document.body.dataset.cp ?? ''
  if (u.kind === 'entry')
    return cp + '/collections/' + u.collection + '/entries/' + u.id
  return cp + (u.kind === 'term' ? '/taxonomies/' + u.collection : '/globals')
}

export interface PickOptions {
  /** The most assets to choose. 0 means any number. */
  max?: number
  /** Limit the choice to images. */
  type?: 'image' | ''
  /** Limit the choice to one container. */
  container?: string
}

// Opens the browser in a dialog. Resolves to the chosen assets, or null.
export function pickAssets({
  max = 0,
  type = '',
  container = '',
}: PickOptions = {}): Promise<Asset[] | null> {
  return new Promise((resolve) => {
    const dialog = document.createElement('dialog')
    const title = type === 'image' ? 'Choose an image' : 'Choose assets'
    dialog.className = 'cp-modal asset-picker'
    dialog.setAttribute('aria-label', title)
    let picked: Asset[] = []
    let result: Asset[] | null = null
    const close = () => dialog.close()
    const done = (items: Asset[]) => {
      if (!items.length) return
      result = remember(items)
      close()
    }
    const draw = () =>
      render(
        html`<header>
            <cms-icon name="Images"></cms-icon>
            <h2>${title}</h2>
            <button
              type="button"
              class="icon-action"
              aria-label="Close"
              @click=${close}
            >
              <cms-icon name="X"></cms-icon>
            </button>
          </header>
          <cms-asset-browser
            pick
            .max=${max}
            .type=${type}
            .container=${container}
            @picked=${(e: CustomEvent<Asset[]>) => {
              picked = e.detail
              draw()
            }}
            @chosen=${(e: CustomEvent<Asset[]>) => done(e.detail)}
          ></cms-asset-browser>
          <footer>
            <button type="button" class="secondary" @click=${close}>
              Cancel</button
            ><button
              type="button"
              class="primary"
              ?disabled=${!picked.length}
              @click=${() => done(picked)}
            >
              ${picked.length > 1
                ? 'Select ' + picked.length + ' assets'
                : 'Select'}
            </button>
          </footer>`,
        dialog,
      )
    dialog.onclose = () => {
      dialog.remove()
      resolve(result)
    }
    draw()
    document.body.append(dialog)
    dialog.showModal()
    const browser = dialog.querySelector('cms-asset-browser')!
    void browser.updateComplete.then(() =>
      browser.querySelector<HTMLInputElement>('input[type=search]')?.focus(),
    )
  })
}

declare global {
  interface HTMLElementTagNameMap {
    'cms-asset-browser': AssetBrowser
  }
}
