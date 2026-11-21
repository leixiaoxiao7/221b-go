import { resetAllOnUserSwitch } from './session.js'

const base = () => import.meta.env.VITE_API_BASE || 'http://127.0.0.1:8000'

export class ApiError extends Error {
  constructor(status, reason, message) {
    super(message || reason || String(status))
    this.status = status
    this.reason = reason
    this.message = message
  }
}

let onUnauthorized = () => resetAllOnUserSwitch()

export function setUnauthorizedHandler(fn) {
  onUnauthorized = fn
}

async function parseError(res) {
  const text = await res.text()
  try {
    const body = JSON.parse(text)
    return new ApiError(
      res.status,
      body.reason || body.code,
      body.message || text,
    )
  } catch {
    return new ApiError(res.status, '', text || res.statusText)
  }
}

export async function request(method, path, { token, body, headers = {} } = {}) {
  const h = { ...headers }
  if (body != null) {
    h['Content-Type'] = 'application/json'
  }
  if (token) {
    h.Authorization = `Bearer ${token}`
  }
  const res = await fetch(`${base()}${path}`, {
    method,
    headers: h,
    body: body != null ? JSON.stringify(body) : undefined,
  })
  if (res.status === 401) {
    onUnauthorized()
    throw new ApiError(401, 'UNAUTHENTICATED', 'unauthenticated')
  }
  if (!res.ok) {
    throw await parseError(res)
  }
  if (res.status === 204) return null
  const ct = res.headers.get('content-type') || ''
  if (ct.includes('application/json')) {
    return res.json()
  }
  return res.text()
}

export function healthz() {
  return request('GET', '/healthz')
}

export function devLogin({ sub, tenant, roles }) {
  return request('POST', '/dev/login', {
    body: { sub, tenant, roles },
  })
}

export function listCases(token) {
  return request('GET', '/v1/cases', { token })
}

export function getCase(token, caseId) {
  return request('GET', `/v1/cases/${encodeURIComponent(caseId)}`, { token })
}

export function getGraph(token, caseId, maxHops = 2) {
  const q = new URLSearchParams({ max_hops: String(maxHops) })
  return request('GET', `/v1/cases/${encodeURIComponent(caseId)}/graph?${q}`, {
    token,
  })
}

function rfc3339ToProtoTimestamp(iso) {
  if (!iso) return undefined
  const ms = Date.parse(iso)
  if (Number.isNaN(ms)) return undefined
  return { seconds: Math.floor(ms / 1000), nanos: (ms % 1000) * 1e6 }
}

export function traceFunds(token, caseId, form) {
  const body = {
    case_id: caseId,
    from_account: form.from_account,
    max_hops: form.max_hops ?? 4,
    max_paths: form.max_paths ?? 20,
  }
  if (form.to_account) body.to_account = form.to_account
  const since = rfc3339ToProtoTimestamp(form.since)
  const until = rfc3339ToProtoTimestamp(form.until)
  if (since) body.since = since
  if (until) body.until = until
  if (form.min_amount_minor) body.min_amount_minor = Number(form.min_amount_minor)
  if (form.currency) body.currency = form.currency
  return request('POST', `/v1/cases/${encodeURIComponent(caseId)}/trace`, {
    token,
    body,
  })
}

export function search(token, caseId, name, kinds) {
  return request('POST', '/v1/radix/search', {
    token,
    body: { case_id: caseId, name, kinds: kinds || undefined },
  })
}

export function adoptHit(token, caseId, hitId) {
  return request('POST', `/v1/cases/${encodeURIComponent(caseId)}/evidence/adopt`, {
    token,
    body: { case_id: caseId, hit_id: hitId },
  })
}

export function ingest(token, alert) {
  return request('POST', '/v1/cases/ingest', {
    token,
    body: { alert },
  })
}

export function startInvestigation(token, caseId) {
  return request('POST', `/v1/cases/${encodeURIComponent(caseId)}/investigate`, {
    token,
    body: {},
  })
}

export function submitReview(token, caseId, recommendation, expectedVersion) {
  return request('POST', `/v1/cases/${encodeURIComponent(caseId)}/review/submit`, {
    token,
    body: {
      case_id: caseId,
      recommendation,
      expected_version: expectedVersion,
    },
  })
}

export function approveReview(token, caseId, decision, expectedVersion) {
  return request('POST', `/v1/cases/${encodeURIComponent(caseId)}/review/approve`, {
    token,
    body: {
      case_id: caseId,
      decision,
      expected_version: expectedVersion,
    },
  })
}

export function verifyAudit(token, caseId) {
  return request('GET', `/v1/cases/${encodeURIComponent(caseId)}/audit/verify`, {
    token,
  })
}