import { afterSave } from './navigation.ts'
import { html, nothing } from 'lit'
import { customElement, property, state } from 'lit/decorators.js'
import { request } from './api.ts'
import './asset-browser.ts'
import type { Container, ContainerSettings, Listing } from './asset-data.ts'
import { ask } from './dialog.ts'
import { PanelElement, message, openDialog } from './element.ts'

type Draft = Omit<Container, 'handle'> & { handle?: string }

/** The Assets page: the browser plus container settings. */
@customElement('cms-asset-manager')
export class AssetManager extends PanelElement {
  /** Disks a container can use. */
  @property({ type: Array }) disks: string[] = []
  /** Who can open the files on each disk. */
  @property({ type: Object }) privacy: Record<
    string,
    'private' | 'public' | 'unknown'
  > = {}
  /** Access rules that can protect a container. */
  @property({ type: Array }) rules: { handle: string; title: string }[] = []
  /** Whether the user may change containers. */
  @property({ type: Boolean }) configure = false

  @state() private current?: Container
  @state() private draft: Draft | null = null
  @state() private error = ''
  @state() private notice = ''
  @state() private busy = false
  // The folder follows the title until someone changes it.
  private ownRoot = false

  private async edit(container?: Container) {
    this.error = ''
    this.ownRoot = false
    this.draft = container
      ? structuredClone(container)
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
    const dialog = await openDialog(this, '.container-settings')
    dialog.querySelector('input')?.focus()
  }
  private close = () =>
    this.find<HTMLDialogElement>('.container-settings').close()
  private change(values: Partial<Draft>, settings?: Partial<ContainerSettings>) {
    if (!this.draft) return
    this.draft = {
      ...this.draft,
      ...values,
      settings: { ...this.draft.settings, ...settings },
    }
  }
  private setTitle(title: string) {
    const follow = !this.draft?.handle && !this.ownRoot
    const root = title
      .toLowerCase()
      .trim()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '')
    this.change({ title }, follow ? { root } : {})
  }

  private async save(event: Event) {
    event.preventDefault()
    if (!this.draft) return
    this.busy = true
    try {
      const { handle, title, disk, settings } = this.draft
      const saved = await request<{ container: string }>(
        '/asset-containers' + (handle ? '/' + handle : ''),
        { title, disk, settings },
      )
      if (this.isConnected)
        afterSave('?container=' + encodeURIComponent(saved.container), 'Container saved.')
    } catch (e) {
      this.error = message(e)
      this.busy = false
    }
  }
  private async removeContainer() {
    if (!this.draft) return
    const { handle, title } = this.draft
    const ok = await ask({
      title: 'Remove “' + title + '”?',
      description:
        'The files stay on the disk, but their titles, alternative text and folders are forgotten. Content that uses them will show missing assets.',
      action: 'Remove container',
      destructive: true,
    })
    if (!ok) return
    try {
      await request('/asset-containers/' + handle + '/delete', {})
      location.assign(location.pathname)
    } catch (e) {
      this.error = message(e)
    }
  }
  private async sync() {
    if (!this.draft) return
    this.busy = true
    this.error = ''
    try {
      const { synced } = await request<{ synced: number }>(
        '/asset-containers/' + this.draft.handle + '/sync',
        {},
      )
      this.close()
      this.notice =
        'Found ' + synced + (synced === 1 ? ' file' : ' files') + ' on the disk.'
      await this.querySelector('cms-asset-browser')?.load()
    } catch (e) {
      this.error = message(e)
    } finally {
      this.busy = false
    }
  }

  protected override render() {
    return html`<div class="asset-page">
      <div class="page-heading">
        <h1><cms-icon name="Images"></cms-icon>Assets</h1>
        ${this.configure
          ? html`<button
                type="button"
                class="secondary"
                ?disabled=${!this.current}
                @click=${() => this.edit(this.current)}
              >
                <cms-icon name="Settings"></cms-icon>Configure</button
              ><button
                type="button"
                class="secondary"
                ?disabled=${!this.current}
                @click=${() => this.edit()}
              >
                <cms-icon name="Plus"></cms-icon>New container
              </button>`
          : nothing}
      </div>
      ${this.notice
        ? html`<p class="notice success" role="status">
            <cms-icon name="Check"></cms-icon><span>${this.notice}</span>
          </p>`
        : nothing}
      <cms-asset-browser
        @loaded=${({ detail }: CustomEvent<Listing>) =>
          (this.current = detail.containers.find(
            (c) => c.handle === detail.container,
          ))}
      ></cms-asset-browser>
      <dialog
        class="cp-modal field-modal container-settings"
        aria-label="Container settings"
        @close=${() => (this.draft = null)}
      >
        ${this.draft ? this.settings(this.draft) : nothing}
      </dialog>
    </div>`
  }

  // Nothing to choose from in an application without rules.
  private access(draft: Draft) {
    const stored = draft.settings.access ?? ''
    const current = stored === 'public' ? '' : stored
    if (!this.rules.length && !current) return nothing
    const gone = current && !this.rules.some((r) => r.handle === current)
    const privacy = this.privacy[draft.disk] ?? 'unknown'
    const blocked = privacy === 'public'
    return html`<label class="full"
      >Who can open the files<select
        class="control"
        name="access"
        ?disabled=${blocked && !current}
        @change=${(e: Event) =>
          this.change({}, { access: (e.target as HTMLSelectElement).value })}
      >
        <option value="" .selected=${!current}>Everyone with the address</option>
        ${this.rules.map(
          ({ handle, title }) =>
            html`<option value=${handle} .selected=${handle === current}>
              ${title}
            </option>`,
        )}
        ${gone
          ? html`<option value=${current} .selected=${true}>${current}</option>`
          : nothing}
      </select>
      <small class="hint"
        >${gone
          ? 'The site has no access rule with this name for files, so visitors can’t open them.'
          : blocked
            ? 'Files on this disk have public addresses. Choose a private disk to protect them.'
            : privacy === 'unknown' && current
              ? 'GoCMS can’t see if this bucket is private. Check that its files can’t be opened directly.'
              : 'With a rule, GoCMS checks it each time someone opens a file.'}</small
      ></label
    >`
  }

  private settings(draft: Draft) {
    const fixed = draft.count > 0
    const toggle = (
      key: 'allow_uploads' | 'create_folders' | 'allow_renaming' | 'allow_moving',
      label: string,
    ) =>
      html`<label class="toggle-label"
        ><input
          type="checkbox"
          class="switch"
          role="switch"
          .checked=${draft.settings[key]}
          @change=${(e: Event) =>
            this.change({}, { [key]: (e.target as HTMLInputElement).checked })}
        />${label}</label
      >`
    return html`<form @submit=${this.save}>
      <header>
        <cms-icon name="HardDrive"></cms-icon>
        <h2>${draft.handle ? 'Configure container' : 'New container'}</h2>
        <button
          type="button"
          class="icon-action"
          aria-label="Close"
          @click=${this.close}
        >
          <cms-icon name="X"></cms-icon>
        </button>
      </header>
      <div class="modal-body">
        <div class="form-grid">
          <label
            >Title<input
              required
              class="control"
              placeholder="Documents"
              .value=${draft.title}
              @input=${(e: Event) =>
                this.setTitle((e.target as HTMLInputElement).value)}
          /></label>
          <label
            >Disk<select
              class="control"
              ?disabled=${fixed}
              @change=${(e: Event) =>
                this.change({ disk: (e.target as HTMLSelectElement).value })}
            >
              ${this.disks.map(
                (disk) =>
                  html`<option value=${disk} .selected=${disk === draft.disk}>
                    ${disk}
                  </option>`,
              )}
            </select></label
          >
          <label class="full"
            >Folder on the disk<input
              class="control font-mono"
              placeholder="Top level of the disk"
              .value=${draft.settings.root ?? ''}
              ?readonly=${fixed}
              @input=${(e: Event) => {
                this.ownRoot = true
                this.change({}, { root: (e.target as HTMLInputElement).value })
              }} />
            <small class="hint"
              >${fixed
                ? 'The disk and folder can’t change while the container has assets.'
                : 'Containers that share a disk each need their own folder.'}</small
            ></label
          >
          ${this.access(draft)} ${toggle('allow_uploads', 'Allow uploads')}
          ${toggle('create_folders', 'Allow new folders')}
          ${toggle('allow_renaming', 'Allow renaming')}
          ${toggle('allow_moving', 'Allow moving')}
        </div>
        <p class="field-error" role="alert">${this.error}</p>
      </div>
      <footer>
        ${draft.handle
          ? html`<button
                type="button"
                class="secondary"
                title="Add files that were put on the disk another way"
                ?disabled=${this.busy}
                @click=${() => this.sync()}
              >
                <cms-icon name="RefreshCw"></cms-icon>Sync with disk</button
              ><button
                type="button"
                class="secondary"
                ?disabled=${this.busy}
                @click=${() => this.removeContainer()}
              >
                <cms-icon name="Trash2"></cms-icon>Remove
              </button>`
          : nothing}
        <button type="submit" class="primary push" ?disabled=${this.busy}>
          Save container
        </button>
      </footer>
    </form>`
  }
}

declare global {
  interface HTMLElementTagNameMap {
    'cms-asset-manager': AssetManager
  }
}
