import { useCallback, useEffect, useState } from 'react'

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

const token = () => document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? ''

async function read<T>(response: Response): Promise<T> {
  if (response.status === 401) {
    location.assign(`/auth/login?return_to=${encodeURIComponent(location.pathname)}`)
    return new Promise(() => {})
  }
  const body = await response.json().catch(() => ({}))
  if (!response.ok) throw new ApiError(response.status, body.message ?? body.error ?? 'That did not work. Please try again.')
  return body
}

export async function ownerApi<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  return read<T>(await fetch(`/owner/api${path}`, {
    method,
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': token() },
    body: body === undefined ? undefined : JSON.stringify(body),
  }))
}

export async function approveDeal(url: string, termsHash: string) {
  await read(await fetch(url, { method: 'POST', body: new URLSearchParams({ csrf: token(), terms_hash: termsHash }) }))
}

export async function orNull<T>(request: Promise<T>): Promise<T | null> {
  try {
    return await request
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) return null
    throw error
  }
}

export function useOwnerData<T>(load: () => Promise<T>) {
  const [state, setState] = useState<{ data?: T; error?: string }>({})
  const reload = useCallback(
    () => load().then((data) => setState({ data }), (error: Error) => setState({ error: error.message })),
    [load],
  )
  useEffect(() => { void reload() }, [reload])
  return { ...state, reload }
}
