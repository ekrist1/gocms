import type { Asset } from './asset-data.ts'

const base = () => document.body.dataset.cp ?? ''
// The form token that the page carries.
export const token = () =>
  document.querySelector<HTMLInputElement>('input[name=_token]')?.value || ''

function problem(status: number, data: { message?: string } | null) {
  if (status === 419)
    return 'Your session expired. Reload the page and sign in.'
  if (status === 403) return 'You don’t have permission to do this.'
  if (status === 413) return 'This file is larger than the server accepts.'
  return data?.message || 'Something went wrong (HTTP ' + status + ').'
}

// GET without a body, POST JSON with one. Rejects with a message that can be shown.
export async function request<T = unknown>(
  path: string,
  body?: object,
): Promise<T> {
  const response = await fetch(base() + path, {
    method: body ? 'POST' : 'GET',
    headers: {
      Accept: 'application/json',
      'X-Requested-With': 'XMLHttpRequest',
      ...(body && {
        'Content-Type': 'application/json',
        'X-CSRF-TOKEN': token(),
      }),
    },
    body: body && JSON.stringify(body),
  })
  const data = await response.json().catch(() => null)
  if (!response.ok) throw Error(problem(response.status, data))
  return data
}

// fetch can't report upload progress, so this uses XMLHttpRequest.
export function upload(
  file: File,
  { container = '', folder = '' }: { container?: string; folder?: string },
  onProgress?: (percent: number) => void,
): Promise<Asset> {
  return new Promise((resolve, reject) => {
    const form = new FormData()
    form.append('container', container)
    form.append('folder', folder)
    form.append('file', file)
    const xhr = new XMLHttpRequest()
    xhr.open('POST', base() + '/assets/upload')
    xhr.setRequestHeader('Accept', 'application/json')
    xhr.setRequestHeader('X-Requested-With', 'XMLHttpRequest')
    xhr.setRequestHeader('X-CSRF-TOKEN', token())
    xhr.upload.onprogress = (e) =>
      e.lengthComputable && onProgress?.(Math.round((e.loaded / e.total) * 100))
    xhr.onload = () => {
      let data = null
      try {
        data = JSON.parse(xhr.responseText)
      } catch {}
      if (xhr.status < 300 && data) resolve(data)
      else reject(Error(problem(xhr.status, data)))
    }
    xhr.onerror = () =>
      reject(Error('The upload was interrupted. Check your connection.'))
    xhr.send(form)
  })
}
