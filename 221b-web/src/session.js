import { reactive } from 'vue'

const TOKEN_KEY = 'b221_token'

export const session = reactive({
  token: '',
  claims: null,
  cases: [],
  caseId: '',
  caseDoc: null,
  graph: null,
  paths: [],
  hits: [],
  events: [],
  chatText: '',
  error: '',
  sseStatus: '',
  pathsTruncated: false,
  graphTruncated: false,
})

export function parseClaims(token) {
  if (!token) return null
  try {
    const parts = token.split('.')
    if (parts.length < 2) return null
    const json = atob(parts[1].replace(/-/g, '+').replace(/_/g, '/'))
    const payload = JSON.parse(json)
    const roles = payload.roles
    return {
      sub: payload.sub,
      tenant: payload.tenant,
      roles: Array.isArray(roles) ? roles : [],
      exp: payload.exp,
    }
  } catch {
    return null
  }
}

export function loadTokenFromStorage() {
  const t = sessionStorage.getItem(TOKEN_KEY) || ''
  session.token = t
  session.claims = parseClaims(t)
  return t !== ''
}

export function saveToken(token) {
  session.token = token.trim()
  if (session.token) {
    sessionStorage.setItem(TOKEN_KEY, session.token)
  } else {
    sessionStorage.removeItem(TOKEN_KEY)
  }
  session.claims = parseClaims(session.token)
}

export function resetCaseState() {
  session.caseId = ''
  session.caseDoc = null
  session.graph = null
  session.paths = []
  session.hits = []
  session.events = []
  session.chatText = ''
  session.pathsTruncated = false
  session.graphTruncated = false
  session.sseStatus = ''
}

export function clearError() {
  session.error = ''
}

export function resetAllOnUserSwitch() {
  session.token = ''
  session.claims = null
  sessionStorage.removeItem(TOKEN_KEY)
  session.cases = []
  resetCaseState()
  session.error = ''
}

export function formatMoney(amountMinor, currency) {
  if (amountMinor == null || amountMinor === '') return ''
  const n = Number(amountMinor)
  if (Number.isNaN(n)) return String(amountMinor)
  const major = (n / 100).toLocaleString(undefined, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })
  const cur = currency || ''
  return cur ? `${cur} ${major}` : major
}

export function caseStateValue(state) {
  if (state == null || state === '') return 0
  if (typeof state === 'number') return state
  const s = String(state)
  if (/^\d+$/.test(s)) return Number(s)
  const map = {
    CASE_STATE_UNSPECIFIED: 0,
    CASE_STATE_NEW: 1,
    CASE_STATE_INVESTIGATING: 2,
    CASE_STATE_WAITING_HUMAN: 3,
    CASE_STATE_PENDING_REVIEW: 4,
    CASE_STATE_PENDING_APPROVAL: 5,
    CASE_STATE_CLOSED_STR: 6,
    CASE_STATE_CLOSED_FP: 7,
  }
  return map[s] ?? 0
}