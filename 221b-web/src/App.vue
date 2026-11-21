<script setup>
import { computed, onMounted, ref, shallowRef } from 'vue'
import Login from './Login.vue'
import CaseList from './CaseList.vue'
import CaseDetail from './CaseDetail.vue'
import EventFeed from './EventFeed.vue'
import * as api from './api.js'
import { ApiError, setUnauthorizedHandler } from './api.js'
import {
  session,
  loadTokenFromStorage,
  resetAllOnUserSwitch,
  resetCaseState,
  clearError,
} from './session.js'
import { visibleActions } from './actions.js'
import { connectWatchCase } from './sse.js'

const loggedIn = ref(false)
const caseDetailRef = shallowRef(null)
const sseAbort = shallowRef(null)
const pendingCaseAbort = shallowRef(null)

const reviewRec = ref('STR')
const approveDecision = ref('APPROVE')

const actions = computed(() => visibleActions(session.claims, session.caseDoc))

onMounted(() => {
  if (loadTokenFromStorage()) {
    loggedIn.value = true
    refreshCases()
  }
  setUnauthorizedHandler(() => {
    abortSSE()
    resetAllOnUserSwitch()
    loggedIn.value = false
  })
})

function abortSSE() {
  sseAbort.value?.abort()
  sseAbort.value = null
}

function abortPendingCase() {
  pendingCaseAbort.value?.abort()
  pendingCaseAbort.value = null
}

function mapError(err) {
  if (!(err instanceof ApiError)) {
    session.error = String(err)
    return
  }
  const { status, reason, message } = err
  switch (reason) {
    case 'FORBIDDEN_CASE':
      session.error = '无权查看该案件'
      session.graph = null
      session.caseDoc = null
      break
    case 'ROLE_REQUIRED':
      session.error = message || '需要相应角色'
      break
    case 'FOUR_EYES_VIOLATION':
      session.error = '四眼：提交人不能批准自己'
      break
    case 'CASE_NOT_FOUND':
      session.error = '案件不存在或不可见'
      session.graph = null
      session.caseDoc = null
      break
  case 'AGENT_UNAVAILABLE':
      session.events.push({ _kind: 'system', text: message || 'Agent 不可用', tone: 'bad' })
      break
    default:
      session.error = message || reason || `HTTP ${status}`
  }
}

async function onLoggedIn() {
  loggedIn.value = true
  clearError()
  await refreshCases()
}

async function refreshCases() {
  if (!session.token) return
  try {
    const res = await api.listCases(session.token)
    session.cases = res.cases || []
    clearError()
  } catch (err) {
    session.cases = []
    mapError(err)
  }
}

async function selectCase(caseId) {
  if (!caseId) return
  abortSSE()
  abortPendingCase()
  const ac = new AbortController()
  pendingCaseAbort.value = ac
  resetCaseState()
  session.caseId = caseId
  clearError()

  try {
    const doc = await api.getCase(session.token, caseId)
    if (ac.signal.aborted) return
    session.caseDoc = doc
    const graph = await api.getGraph(session.token, caseId, 2)
    if (ac.signal.aborted) return
    session.graph = graph
    session.graphTruncated = Boolean(graph.truncated)
    startSSE(caseId)
  } catch (err) {
    if (ac.signal.aborted) return
    mapError(err)
  } finally {
    if (pendingCaseAbort.value === ac) pendingCaseAbort.value = null
  }
}

function onSSEEvent(ev) {
  if (!ev) return
  const t = ev.type
  if (t === 'agent.text_delta' && ev.ephemeral) {
    let text = ''
    try {
      const p = JSON.parse(ev.payload_json || '{}')
      text = p.text ?? ev.payload_json
    } catch {
      text = ev.payload_json || ''
    }
    session.chatText += text
    return
  }
  if (session.chatText) {
    session.events.push({ _kind: 'assistant', text: session.chatText })
    session.chatText = ''
  }
  if (t === 'finding.accepted') {
    session.events.push({ _kind: 'system', text: 'finding.accepted', tone: 'good' })
    selectCase(session.caseId)
    return
  }
  if (t === 'finding.rejected') {
    session.events.push({ _kind: 'system', text: ev.payload_json || 'finding.rejected', tone: 'bad' })
    return
  }
  if (t === 'state.changed') {
    session.events.push({ _kind: 'system', text: 'state.changed' })
    selectCase(session.caseId)
    return
  }
  session.events.push(ev)
}

function startSSE(caseId) {
  abortSSE()
  const ac = new AbortController()
  sseAbort.value = ac
  connectWatchCase(caseId, session.token, onSSEEvent, ac.signal)
}

function switchUser() {
  abortSSE()
  abortPendingCase()
  resetAllOnUserSwitch()
  loggedIn.value = false
}

async function runTrace() {
  if (!session.caseId) return
  const form = caseDetailRef.value?.traceForm
  if (!form) return
  clearError()
  try {
    const res = await api.traceFunds(session.token, session.caseId, form)
    session.paths = res.paths || []
    session.pathsTruncated = Boolean(res.truncated)
  } catch (err) {
    mapError(err)
    if (err instanceof ApiError && err.reason === 'CASE_VERSION_CONFLICT') {
      await selectCase(session.caseId)
    }
  }
}

async function runSearch() {
  if (!session.caseId) return
  const name = caseDetailRef.value?.searchName?.value
  clearError()
  try {
    const res = await api.search(session.token, session.caseId, name)
    session.hits = res.hits || []
  } catch (err) {
    mapError(err)
  }
}

async function runAdopt() {
  const hit = session.hits[0]
  if (!session.caseId || !hit) {
    session.error = '请先检索并确保有命中'
    return
  }
  const hitId = hit.hit_id || hit.hitId
  clearError()
  try {
    await api.adoptHit(session.token, session.caseId, hitId)
    await selectCase(session.caseId)
    await refreshCases()
  } catch (err) {
    mapError(err)
  }
}

const DEMO_ALERT = {
  alert_id: 'AL-demo-ui',
  tenant_id: 'bank-hk-01',
  source: 'payment_message',
  case_key: 'HK001',
  subjects: [
    {
      names: [
        { text: '张伟', lang: 'zh' },
        { text: 'ZHANG Wei', lang: 'en' },
      ],
      accounts: ['HK001'],
    },
  ],
  txns: [
    {
      txn_id: 't1',
      from_account: 'HK001',
      to_account: 'HK002',
      amount_minor: 5000000,
      currency: 'HKD',
      booked_at: { seconds: 1773540000 },
    },
  ],
}

async function runIngest() {
  clearError()
  try {
    await api.ingest(session.token, DEMO_ALERT)
    session.error = '告警已灌入（请切换 analyst 刷新列表）'
    await refreshCases()
  } catch (err) {
    mapError(err)
  }
}

async function runInvestigate() {
  clearError()
  try {
    await api.startInvestigation(session.token, session.caseId)
  } catch (err) {
    mapError(err)
  }
}

async function runSubmitReview() {
  if (!session.caseDoc) return
  clearError()
  try {
    await api.submitReview(
      session.token,
      session.caseId,
      reviewRec.value,
      session.caseDoc.version,
    )
    await selectCase(session.caseId)
  } catch (err) {
    mapError(err)
  }
}

async function runApprove() {
  if (!session.caseDoc) return
  clearError()
  try {
    await api.approveReview(
      session.token,
      session.caseId,
      approveDecision.value,
      session.caseDoc.version,
    )
    await selectCase(session.caseId)
  } catch (err) {
    mapError(err)
  }
}

async function runVerifyAudit() {
  clearError()
  try {
    const res = await api.verifyAudit(session.token, session.caseId)
    session.error = `审计校验 ok=${res.ok} events=${res.events}`
  } catch (err) {
    mapError(err)
  }
}
</script>

<template>
  <Login v-if="!loggedIn" @logged-in="onLoggedIn" />
  <div v-else class="shell">
    <header class="top">
      <strong>221b 调查白板</strong>
      <span v-if="session.claims">
        {{ session.claims.sub }} @ {{ session.claims.tenant }}
        <span v-for="r in session.claims.roles" :key="r" class="role">{{ r }}</span>
      </span>
      <button type="button" class="link" @click="switchUser">切换用户</button>
    </header>

    <div class="cols">
      <CaseList @select="selectCase" />
      <CaseDetail ref="caseDetailRef" @open-case-id="selectCase" />
      <EventFeed />
    </div>

    <footer class="actions">
      <p v-if="session.error" class="err-bar">{{ session.error }}</p>
      <hr />
      <div class="btn-row">
        <button v-if="actions.ingestDemo" type="button" @click="runIngest">
          灌一条演示告警
        </button>
        <button v-if="actions.trace" type="button" @click="runTrace">追踪资金</button>
        <button v-if="actions.search" type="button" @click="runSearch">Search</button>
        <button v-if="actions.adopt" type="button" @click="runAdopt">Adopt 首条命中</button>
        <button v-if="actions.startInvestigation" type="button" @click="runInvestigate">
          开始调查
        </button>
        <template v-if="actions.submitReview">
          <select v-model="reviewRec">
            <option value="STR">STR</option>
            <option value="FP">FP</option>
          </select>
          <button type="button" @click="runSubmitReview">提交复核</button>
        </template>
        <template v-if="actions.approveReview">
          <select v-model="approveDecision">
            <option value="APPROVE">APPROVE</option>
            <option value="RETURN">RETURN</option>
          </select>
          <button type="button" @click="runApprove">批准 / 退回</button>
        </template>
        <button v-if="actions.verifyAudit" type="button" @click="runVerifyAudit">
          校验审计
        </button>
      </div>
    </footer>
  </div>
</template>

<style>
* {
  box-sizing: border-box;
}
body {
  margin: 0;
  font-family: system-ui, sans-serif;
  font-size: 14px;
}
.shell {
  display: flex;
  flex-direction: column;
  height: 100vh;
}
.top {
  display: flex;
  align-items: center;
  gap: 1rem;
  padding: 0.5rem 1rem;
  border-bottom: 1px solid #ddd;
  background: #f5f5f5;
}
.role {
  display: inline-block;
  margin-left: 0.25rem;
  padding: 0.1rem 0.35rem;
  background: #ddd;
  border-radius: 4px;
  font-size: 0.75rem;
}
.cols {
  display: flex;
  flex: 1;
  min-height: 0;
}
.cols > :first-child {
  width: 220px;
  flex-shrink: 0;
}
.cols > :last-child {
  width: 280px;
  flex-shrink: 0;
}
.actions {
  border-top: 1px solid #ddd;
  padding: 0.5rem 1rem;
  background: #fafafa;
}
.err-bar {
  color: #a00;
  margin: 0 0 0.5rem;
}
.btn-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  align-items: center;
}
button.link {
  margin-left: auto;
  background: none;
  border: none;
  color: #1a4d8f;
  cursor: pointer;
  text-decoration: underline;
}
</style>