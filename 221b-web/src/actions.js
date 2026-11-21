import { caseStateValue } from './session.js'

function hasRole(claims, ...roles) {
  if (!claims?.roles) return false
  return roles.some((r) => claims.roles.includes(r))
}

function isReader(claims) {
  return hasRole(claims, 'analyst', 'mlro')
}

export function visibleActions(claims, caseDoc) {
  const hasCase = Boolean(caseDoc?.case_id || caseDoc?.caseId)
  const state = caseStateValue(caseDoc?.state)

  return {
    ingestDemo: hasRole(claims, 'ingestor'),
    trace: isReader(claims) && hasCase,
    search: isReader(claims) && hasCase,
    adopt: isReader(claims) && hasCase,
    startInvestigation: hasRole(claims, 'analyst') && state === 1,
    submitReview: hasRole(claims, 'analyst') && state === 4,
    approveReview: hasRole(claims, 'mlro') && state === 5,
    verifyAudit: hasCase,
  }
}