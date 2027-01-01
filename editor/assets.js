import { request, upload } from './api.js'
import { ask, askForm } from './dialog.js'

// Assets that the current document refers to, keyed by "container::path".
export const library = JSON.parse(
  document.querySelector('[data-library]')?.dataset.library || '{}',
)
export const remember = (items) => {
  for (const item of items) library[item.ref] = item
  return items
}
// Statamic documents write "asset::container::path" in rich text images.
export const lookup = (ref) =>
  library[String(ref ?? '').replace(/^asset::(?=.+::)/, '')]

export function size(bytes) {
  if (bytes < 1000) return bytes + ' B'
  const unit = bytes < 1e6 ? ['KB', 1e3] : ['MB', 1e6]
  return (bytes / unit[1]).toFixed(bytes / unit[1] < 10 ? 1 : 0) + ' ' + unit[0]
}
export const position = (focus) => {
  const [x, y] = String(focus || '').split('-')
  return x && y ? x + '% ' + y + '%' : '50% 50%'
}
export const fileIcon = (item) =>
  item.mime.startsWith('video/')
    ? 'Video'
    : item.mime.startsWith('audio/')
      ? 'Music'
      : /pdf|text|document/.test(item.mime)
        ? 'FileText'
        : 'File'

const template = `
<div class="asset-browser" x-data="assetBrowser" :class="dragging && 'dragging'"
  @dragenter.prevent="if(hasFiles($event)) {depth++; dragging=true}" @dragover.prevent
  @dragleave="if(--depth<=0) {depth=0; dragging=false}" @drop.prevent="depth=0; dragging=false; add($event.dataTransfer.files)">
  <div class="asset-tools">
    <label class="container-picker" x-show="containers.length>1 && !options.container"><cms-icon name="HardDrive"></cms-icon>
      <select aria-label="Container" :value="container" @change="go($el.value,'')">
        <template x-for="c in containers" :key="c.handle"><option :value="c.handle" x-text="c.title" :selected="c.handle===container"></option></template>
      </select>
    </label>
    <label class="search-box"><cms-icon name="Search"></cms-icon><input type="search" :placeholder="'Search '+(current?.title||'assets')" aria-label="Search assets" x-model="q" @input.debounce.250ms="page=1; load()" @keydown.enter.prevent></label>
    <select class="control" aria-label="Sort" x-model="sort" @change="page=1; load()"><option value="name">Name</option><option value="newest">Newest</option><option value="size">Largest</option></select>
    <div class="segmented" role="group" aria-label="Layout">
      <button type="button" title="Grid" :aria-pressed="view==='grid'" @click="layout('grid')"><cms-icon name="LayoutGrid"></cms-icon></button>
      <button type="button" title="List" :aria-pressed="view==='list'" @click="layout('list')"><cms-icon name="List"></cms-icon></button>
    </div>
    <button type="button" class="secondary" x-show="can.upload && current?.settings.create_folders && !q" @click="newFolder()"><cms-icon name="FolderPlus"></cms-icon>New folder</button>
    <button type="button" x-show="can.upload && current?.settings.allow_uploads" :class="options.pick?'secondary':'primary'" @click="$refs.files.click()"><cms-icon name="Upload"></cms-icon>Upload</button>
    <input type="file" hidden multiple x-ref="files" :accept="options.type==='image'?'image/*':null" @change="add($el.files); $el.value=''">
  </div>

  <div class="asset-path">
    <nav aria-label="Folders">
      <button type="button" @click="go(container,'')" x-text="current?.title" :aria-current="!folder && !q ? 'page' : null"></button>
      <template x-for="crumb in q ? [] : crumbs" :key="crumb.path"><span><cms-icon name="ChevronRight"></cms-icon><button type="button" @click="go(container,crumb.path)" x-text="crumb.name" :aria-current="crumb.path===folder?'page':null"></button></span></template>
      <span x-show="q" class="hint">Results in every folder</span>
    </nav>
    <div class="row-actions" x-show="folder && !q && !options.pick">
      <button type="button" class="icon-action" title="Rename or move folder" x-show="can.edit && (current?.settings.allow_renaming || current?.settings.allow_moving)" @click="editFolder()"><cms-icon name="Pencil"></cms-icon></button>
      <button type="button" class="icon-action destructive" title="Delete folder" x-show="can.delete" @click="deleteFolder()"><cms-icon name="Trash2"></cms-icon></button>
    </div>
    <span class="hint" x-text="total+(total===1?' file':' files')"></span>
  </div>

  <div class="bulk-bar" x-show="picked.length && !options.pick" x-cloak>
    <strong x-text="picked.length+' selected'"></strong>
    <button type="button" class="secondary" x-show="can.edit && current?.settings.allow_moving" @click="movePicked()"><cms-icon name="FolderInput"></cms-icon>Move</button>
    <button type="button" class="secondary" x-show="can.delete" @click="deletePicked()"><cms-icon name="Trash2"></cms-icon>Delete</button>
    <button type="button" class="icon-action" title="Clear selection" @click="picked=[]"><cms-icon name="X"></cms-icon></button>
  </div>

  <ul class="upload-list" x-show="uploads.length" aria-live="polite">
    <template x-for="job in uploads" :key="job.id"><li :class="job.error && 'failed'">
      <span x-text="job.name"></span>
      <progress max="100" x-show="!job.error" :value="job.progress"></progress>
      <small x-show="job.error" x-text="job.error"></small>
      <button type="button" class="icon-action" x-show="job.error" title="Dismiss" @click="uploads=uploads.filter(j=>j.id!==job.id)"><cms-icon name="X"></cms-icon></button>
    </li></template>
  </ul>
  <p class="notice failure" role="alert" x-show="error"><cms-icon name="CircleAlert"></cms-icon><span x-text="error"></span></p>

  <div class="asset-scroll" :aria-busy="loading">
    <div class="folder-grid" x-show="children.length && !q">
      <template x-for="child in children" :key="child.path">
        <button type="button" class="folder-tile" @click="go(container,child.path)" @dragover.prevent="$el.classList.add('over')" @dragleave="$el.classList.remove('over')"
          @drop="$el.classList.remove('over'); if(moving.length){$event.stopPropagation(); $event.preventDefault(); moveTo(moving,child.path)}">
          <cms-icon name="Folder"></cms-icon><span x-text="child.name"></span>
        </button>
      </template>
    </div>
    <div :class="view==='grid'?'asset-grid':'asset-list'">
      <template x-for="item in assets" :key="item.id">
        <div class="asset-tile" :class="isPicked(item) && 'picked'" :draggable="!options.pick && can.edit && !!current?.settings.allow_moving"
          @dragstart="moving=isPicked(item)?picked.map(i=>i.id):[item.id]; $event.dataTransfer.setData('text/plain',item.ref)" @dragend="moving=[]">
          <button type="button" class="asset-open" :aria-label="(options.pick?'Select ':'Edit ')+item.name" :aria-pressed="options.pick?isPicked(item):null" @click="options.pick?toggle(item):open(item)" @dblclick="if(options.pick) {picked=[item]; options.done([item])}">
            <span class="asset-thumb"><template x-if="item.image && item.url"><img loading="lazy" draggable="false" :src="item.url" alt="" :style="{objectPosition:position(item.focus)}"></template>
              <template x-if="!item.image || !item.url"><span><cms-icon :name="fileIcon(item)"></cms-icon><b x-text="item.ext||'file'"></b></span></template></span>
            <span class="asset-name"><span x-text="item.name" :title="item.path"></span>
              <small x-text="(q && item.folder ? item.folder+' · ' : '') + (item.width ? item.width+'×'+item.height+' · ' : '') + size(item.size)"></small></span>
          </button>
          <label class="asset-check" x-show="options.pick || can.edit || can.delete"><input type="checkbox" :checked="isPicked(item)" @change="toggle(item); $el.checked=isPicked(item)" :aria-label="'Select '+item.name"></label>
        </div>
      </template>
    </div>
    <div class="asset-empty" x-show="!loading && !assets.length && (q || !children.length)">
      <cms-icon :name="q?'Search':'Images'"></cms-icon>
      <strong x-text="q?'No files match your search':'This folder is empty'"></strong>
      <p class="hint" x-text="q?'Search looks at file names, folders, titles and alternative text.':can.upload && current?.settings.allow_uploads?'Drop files anywhere here, or use Upload.':''"></p>
    </div>
    <div class="pager" x-show="pages>1">
      <button type="button" class="secondary" :disabled="page<2" @click="page--; load()"><cms-icon name="ChevronLeft"></cms-icon>Previous</button>
      <span class="hint" x-text="'Page '+page+' of '+pages"></span>
      <button type="button" class="secondary" :disabled="page>=pages" @click="page++; load()">Next<cms-icon name="ChevronRight"></cms-icon></button>
    </div>
  </div>
  <div class="drop-cover" x-show="dragging" x-cloak><cms-icon name="Upload"></cms-icon><span x-text="'Drop to upload to '+(folder||current?.title)"></span></div>

  <dialog x-ref="detail" class="cp-modal asset-detail" aria-label="Asset details" @close="detail=null">
    <template x-if="detail"><form @submit.prevent="save()">
      <header><cms-icon :name="detail.image?'Image':fileIcon(detail)"></cms-icon><h2 x-text="detail.name"></h2>
        <button type="button" class="icon-action" aria-label="Close" @click="$refs.detail.close()"><cms-icon name="X"></cms-icon></button></header>
      <div class="detail-body">
        <div class="detail-preview">
          <template x-if="detail.image && detail.url"><div>
            <button type="button" class="focal" title="Click the most important part of the image" :disabled="!can.edit" @click="setFocus($event)"><img :src="detail.url" :alt="detail.alt"><i :style="focusStyle"></i></button>
            <p class="hint">Click the image to set the focal point.</p></div></template>
          <template x-if="!detail.image"><div class="asset-thumb"><span><cms-icon :name="fileIcon(detail)"></cms-icon><b x-text="detail.ext"></b></span></div></template>
        </div>
        <div class="detail-fields">
          <label>Filename<span class="with-suffix"><input class="control" x-model="detail.stem" :readonly="!can.edit || !current?.settings.allow_renaming"><span x-text="detail.ext?'.'+detail.ext:''"></span></span></label>
          <label>Title<input class="control" x-model="detail.title" :readonly="!can.edit"></label>
          <label x-show="detail.image">Alternative text<textarea class="control" rows="2" x-model="detail.alt" :readonly="!can.edit"></textarea><small class="hint">Describes the image for people who can’t see it.</small></label>
          <dl>
            <div><dt>Folder</dt><dd x-text="detail.folder||'/'"></dd></div>
            <div><dt>Size</dt><dd x-text="size(detail.size)+(detail.width?' · '+detail.width+' × '+detail.height:'')"></dd></div>
            <div><dt>Type</dt><dd x-text="detail.mime"></dd></div>
            <div><dt>Reference</dt><dd><code x-text="detail.ref"></code></dd></div>
            <div><dt>Used in</dt><dd>
              <span x-show="usage===null">Checking…</span><span x-show="usage?.length===0">No content</span>
              <template x-for="u in usage||[]"><a :href="usageLink(u)" x-text="u.title"></a></template></dd></div>
          </dl>
          <p class="field-error" role="alert" x-text="detailError"></p>
        </div>
      </div>
      <footer>
        <button type="button" class="secondary" x-show="can.delete" @click="deleteDetail()"><cms-icon name="Trash2"></cms-icon>Delete</button>
        <a class="secondary push" target="_blank" rel="noopener" :href="detail.url" x-show="detail.url"><cms-icon name="ExternalLink"></cms-icon>Open</a>
        <button type="submit" class="primary" x-show="can.edit" :disabled="saving">Save changes</button>
      </footer>
    </form></template>
  </dialog>
</div>`

let jobs = 0
export function assetBrowser() {
  return {
    options: {},
    containers: [],
    container: '',
    folder: '',
    folders: [],
    assets: [],
    total: 0,
    page: 1,
    pages: 1,
    can: {},
    q: '',
    sort: 'name',
    view: localStorage.getItem('gocms.assets') || 'grid',
    picked: [],
    uploads: [],
    moving: [],
    depth: 0,
    dragging: false,
    loading: true,
    error: '',
    detail: null,
    detailError: '',
    usage: null,
    saving: false,
    latest: 0,
    size,
    position,
    fileIcon,
    init() {
      this.options = this.$root.assetOptions || {}
      this.container = this.options.container || ''
      if (this.options.pick) return this.load()
      const read = () => {
        const url = new URLSearchParams(location.search)
        this.container = url.get('container') || ''
        this.folder = url.get('folder') || ''
        this.picked = []
        this.q = ''
        this.load()
      }
      read()
      addEventListener('popstate', read)
      addEventListener('assets-changed', () => this.load())
    },
    get current() {
      return this.containers.find((c) => c.handle === this.container)
    },
    get crumbs() {
      return this.folder
        ? this.folder.split('/').map((name, i, all) => ({
            name,
            path: all.slice(0, i + 1).join('/'),
          }))
        : []
    },
    get children() {
      const prefix = this.folder ? this.folder + '/' : ''
      return this.folders
        .filter(
          (f) => f.startsWith(prefix) && !f.slice(prefix.length).includes('/'),
        )
        .map((path) => ({ path, name: path.slice(prefix.length) }))
    },
    get focusStyle() {
      const [x, y] = position(this.detail?.focus).split(' ')
      return { left: x, top: y }
    },
    hasFiles: (event) => event.dataTransfer?.types.includes('Files'),
    layout(view) {
      this.view = view
      localStorage.setItem('gocms.assets', view)
    },
    async load() {
      const id = ++this.latest
      this.loading = true
      const query = new URLSearchParams({
        container: this.container,
        folder: this.folder,
        q: this.q,
        sort: this.sort,
        page: this.page,
        type: this.options.type || '',
      })
      try {
        const data = await request('/assets/browse?' + query)
        if (id !== this.latest) return
        this.error = ''
        // Deleting the last file on a page leaves that page empty.
        if (data.page > data.pages) {
          this.page = data.pages
          return this.load()
        }
        Object.assign(this, data)
        dispatchEvent(new CustomEvent('assets-loaded', { detail: data }))
      } catch (e) {
        if (id === this.latest) this.error = e.message
      } finally {
        if (id === this.latest) this.loading = false
      }
    },
    go(container, folder) {
      if (!this.options.pick || container !== this.container) this.picked = []
      Object.assign(this, { container, folder, q: '', page: 1 })
      if (!this.options.pick)
        history.pushState(
          null,
          '',
          '?' + new URLSearchParams({ container, folder }),
        )
      return this.load()
    },
    isPicked(item) {
      return this.picked.some((p) => p.id === item.id)
    },
    toggle(item) {
      if (this.isPicked(item))
        this.picked = this.picked.filter((p) => p.id !== item.id)
      else if (this.options.pick && this.options.max === 1) this.picked = [item]
      else if (!this.options.max || this.picked.length < this.options.max)
        this.picked = [...this.picked, item]
    },
    async act(path, body) {
      try {
        const result = await request(path, body)
        await this.load()
        return result
      } catch (e) {
        await this.load()
        this.error = e.message
      }
    },
    async add(files) {
      if (!files.length || !this.can.upload) return
      this.uploads = this.uploads.filter((job) => !job.error)
      const queue = [...files].map((file) => {
        const id = ++jobs
        this.uploads.push({ id, name: file.name, progress: 0, error: '' })
        return { file, job: this.uploads.at(-1) }
      })
      const target = { container: this.container, folder: this.folder }
      const added = []
      const worker = async () => {
        for (let next; (next = queue.shift());) {
          const { file, job } = next
          try {
            if (this.maxUpload && file.size > this.maxUpload)
              throw Error('Larger than the ' + size(this.maxUpload) + ' limit')
            added.push(await upload(file, target, (n) => (job.progress = n)))
            this.uploads = this.uploads.filter((j) => j.id !== job.id)
          } catch (e) {
            job.error = e.message
          }
        }
      }
      await Promise.all([worker(), worker(), worker()])
      await this.load()
      if (this.options.pick)
        for (const item of added)
          if (this.options.type !== 'image' || item.image) this.toggle(item)
    },
    async newFolder() {
      const name = await ask({
        title: 'New folder',
        label: 'Folder name',
        description: 'Created in ' + (this.folder || this.current.title) + '.',
        action: 'Create folder',
        validate: (v) => (v ? '' : 'Enter a name.'),
      })
      if (name)
        await this.act('/asset-folders', {
          container: this.container,
          parent: this.folder,
          name,
        })
    },
    folderOptions(skip) {
      return [
        ['', this.current.title + ' (top level)'],
        ...this.folders
          .filter((f) => !skip || (f !== skip && !f.startsWith(skip + '/')))
          .map((f) => [f, f]),
      ]
    },
    async editFolder() {
      const parts = this.folder.split('/')
      const name = parts.pop()
      const values = await askForm({
        title: 'Rename or move folder',
        icon: 'Folder',
        action: 'Save',
        fields: [
          { name: 'name', label: 'Name', value: name, required: true },
          {
            name: 'parent',
            label: 'Location',
            value: parts.join('/'),
            options: this.folderOptions(this.folder),
            help: 'Content that uses these files is updated.',
          },
        ],
      })
      if (!values) return
      const moved = await this.act('/asset-folders/move', {
        container: this.container,
        folder: this.folder,
        ...values,
      })
      if (moved) await this.go(this.container, moved.folder)
    },
    async deleteFolder() {
      const ok = await ask({
        title: 'Delete “' + this.folder.split('/').pop() + '”?',
        description:
          'This deletes every file and folder inside it. Content that uses those files will show missing assets.',
        action: 'Delete folder',
        destructive: true,
      })
      if (!ok) return
      const gone = await this.act('/asset-folders/delete', {
        container: this.container,
        folder: this.folder,
      })
      if (gone)
        await this.go(
          this.container,
          this.folder.split('/').slice(0, -1).join('/'),
        )
    },
    async moveTo(ids, folder) {
      const moved = await this.act('/assets/move', {
        container: this.container,
        ids,
        folder,
      })
      if (moved) this.picked = []
    },
    async movePicked() {
      const values = await askForm({
        title: 'Move ' + this.picked.length + ' assets',
        icon: 'FolderInput',
        action: 'Move',
        fields: [
          {
            name: 'folder',
            label: 'Folder',
            value: this.folder,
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
    },
    async deletePicked() {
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
        container: this.container,
        ids: this.picked.map((p) => p.id),
      })
      if (gone) this.picked = []
    },
    open(item) {
      this.detail = { ...item }
      this.detailError = ''
      this.usage = null
      this.$refs.detail.showModal()
      request('/assets/' + item.id + '/usage')
        .then((usage) => this.detail?.id === item.id && (this.usage = usage))
        .catch((e) => (this.detailError = e.message))
    },
    usageLink(u) {
      const cp = document.body.dataset.cp
      return u.kind === 'entry'
        ? cp + '/collections/' + u.collection + '/entries/' + u.id
        : u.kind === 'term'
          ? cp + '/taxonomies/' + u.collection
          : cp + '/globals'
    },
    setFocus(event) {
      const box = event.currentTarget.getBoundingClientRect()
      // A keyboard click has no position.
      if (!event.detail) return
      const at = (n, start, length) =>
        Math.min(100, Math.max(0, Math.round(((n - start) / length) * 100)))
      this.detail.focus =
        at(event.clientX, box.left, box.width) +
        '-' +
        at(event.clientY, box.top, box.height) +
        '-1'
    },
    async save() {
      this.saving = true
      try {
        const { id, stem: name, title, alt, focus } = this.detail
        await request('/assets/' + id, { name, title, alt, focus })
        this.$refs.detail.close()
        await this.load()
      } catch (e) {
        this.detailError = e.message
      } finally {
        this.saving = false
      }
    },
    async deleteDetail() {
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
      this.$refs.detail.close()
      await this.act('/assets/delete', { container: this.container, ids: [id] })
    },
  }
}

// Opens the browser in a dialog. Resolves to the chosen assets, or null.
// container limits the choice to one container, and type: 'image' to images.
export function pickAssets({ max = 0, type = '', container = '' } = {}) {
  return new Promise((resolve) => {
    const dialog = document.createElement('dialog')
    dialog.className = 'cp-modal asset-picker'
    dialog.setAttribute(
      'aria-label',
      type === 'image' ? 'Choose an image' : 'Choose assets',
    )
    dialog.innerHTML = `<header><cms-icon name="Images"></cms-icon><h2></h2><button type="button" class="icon-action" aria-label="Close"><cms-icon name="X"></cms-icon></button></header>
      ${template}
      <footer x-data="{n:0}" @picked.window="n=$event.detail"><button type="button" class="secondary">Cancel</button><button type="button" class="primary" :disabled="!n" x-text="n>1?'Select '+n+' assets':'Select'"></button></footer>`
    dialog.querySelector('h2').textContent = dialog.getAttribute('aria-label')
    let result = null
    const done = (items) => {
      if (!items.length) return
      result = remember(JSON.parse(JSON.stringify(items)))
      dialog.close()
    }
    const browser = dialog.querySelector('.asset-browser')
    browser.assetOptions = { pick: true, max, type, container, done }
    browser.setAttribute(
      'x-effect',
      "$dispatch('picked', picked.length); $root.chosen = picked",
    )
    dialog.querySelector('header button').onclick = dialog.querySelector(
      'footer .secondary',
    ).onclick = () => dialog.close()
    dialog.querySelector('footer .primary').onclick = () =>
      done(browser.chosen || [])
    dialog.onclose = (e) => {
      if (e.target !== dialog) return
      dialog.remove()
      resolve(result)
    }
    document.body.append(dialog)
    dialog.showModal()
    dialog.querySelector('input[type=search]').focus()
  })
}

// The assets fieldtype. Limited to one container, it stores bare paths like
// Statamic does. Otherwise it stores "container::path".
export function assetField() {
  return {
    // Alpine puts undeclared properties on the outer form, where fields would share them.
    multiple: false,
    container: '',
    max: 0,
    refs: [],
    uploading: 0,
    error: '',
    over: false,
    from: null,
    size,
    position,
    fileIcon,
    init() {
      const { value, multiple, container, max } = this.$el.dataset
      const v = JSON.parse(value || 'null')
      this.refs = Array.isArray(v) ? v : v ? [v] : []
      this.multiple = multiple === 'true'
      this.container = container || ''
      this.max = this.multiple ? Number(max) || 0 : 1
    },
    get value() {
      return JSON.stringify(this.multiple ? this.refs : (this.refs[0] ?? ''))
    },
    get full() {
      return this.max > 0 && this.refs.length >= this.max
    },
    item(ref) {
      return lookup(this.container ? this.container + '::' + ref : ref)
    },
    changed() {
      this.$nextTick(() =>
        this.$root.dispatchEvent(new Event('input', { bubbles: true })),
      )
    },
    add(items) {
      remember(items)
      const refs = items.map((i) => (this.container ? i.path : i.ref))
      const all = this.max === 1 ? refs : [...this.refs, ...refs]
      this.refs = [...new Set(all)].slice(0, this.max || undefined)
      this.changed()
    },
    async browse() {
      const max = this.max > 1 ? this.max - this.refs.length : this.max
      const items = await pickAssets({ max, container: this.container })
      if (items) this.add(items)
    },
    async drop(files) {
      this.over = false
      this.error = ''
      for (const file of files) {
        this.uploading++
        try {
          this.add([await upload(file, { container: this.container })])
        } catch (e) {
          this.error = file.name + ': ' + e.message
        } finally {
          this.uploading--
        }
      }
    },
    remove(index) {
      this.refs = this.refs.filter((_, i) => i !== index)
      this.changed()
    },
    move(from, to) {
      if (from === null || to < 0 || to >= this.refs.length || from === to)
        return
      const refs = [...this.refs]
      refs.splice(to, 0, ...refs.splice(from, 1))
      this.refs = refs
      this.changed()
    },
  }
}

// A text input for an image address, with a button to pick an asset instead.
export function assetInput() {
  return {
    async browse() {
      const [image] = (await pickAssets({ max: 1, type: 'image' })) || []
      if (!image) return
      this.$refs.input.value = image.ref
      this.$refs.input.dispatchEvent(new Event('input', { bubbles: true }))
    },
  }
}

// The Assets page: the browser plus container settings.
export function assetManager() {
  return {
    data: { containers: [], can: {} },
    disks: [],
    draft: null,
    error: '',
    busy: false,
    notice: '',
    init() {
      this.disks = JSON.parse(this.$el.dataset.disks)
      addEventListener('assets-loaded', (e) => (this.data = e.detail))
      this.$refs.browser.innerHTML = template
    },
    get current() {
      return this.data.containers.find((c) => c.handle === this.data.container)
    },
    edit(container) {
      this.error = ''
      this.draft = container
        ? JSON.parse(JSON.stringify(container))
        : {
            title: '',
            disk: this.current?.disk || this.disks[0],
            count: 0,
            settings: {
              root: '',
              allow_uploads: true,
              allow_downloading: true,
              allow_renaming: true,
              allow_moving: true,
              create_folders: true,
            },
          }
      this.draft.settings.root ??= ''
      // Wait for the form, so that its first field gets focus.
      this.$nextTick(() => {
        this.$refs.settings.showModal()
        this.$refs.settings.querySelector('input').focus()
      })
    },
    async save() {
      this.busy = true
      try {
        const { handle, title, disk, settings } = this.draft
        const saved = await request(
          '/asset-containers' + (handle ? '/' + handle : ''),
          { title, disk, settings },
        )
        location.assign('?container=' + encodeURIComponent(saved.container))
      } catch (e) {
        this.error = e.message
        this.busy = false
      }
    },
    async remove() {
      const ok = await ask({
        title: 'Remove “' + this.draft.title + '”?',
        description:
          'The files stay on the disk, but their titles, alternative text and folders are forgotten. Content that uses them will show missing assets.',
        action: 'Remove container',
        destructive: true,
      })
      if (!ok) return
      try {
        await request('/asset-containers/' + this.draft.handle + '/delete', {})
        location.assign(location.pathname)
      } catch (e) {
        this.error = e.message
      }
    },
    async sync() {
      this.busy = true
      this.error = ''
      try {
        const { synced } = await request(
          '/asset-containers/' + this.draft.handle + '/sync',
          {},
        )
        this.$refs.settings.close()
        this.notice =
          'Found ' +
          synced +
          (synced === 1 ? ' file' : ' files') +
          ' on the disk.'
        dispatchEvent(new Event('assets-changed'))
      } catch (e) {
        this.error = e.message
      } finally {
        this.busy = false
      }
    },
  }
}
