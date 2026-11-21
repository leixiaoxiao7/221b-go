<script setup>
import { reactive } from 'vue'
import { session, formatMoney } from './session.js'

const emit = defineEmits(['open-case-id'])

const manualId = reactive({ value: '' })

const traceForm = reactive({
  from_account: 'HK001',
  to_account: 'TH004',
  since: '2026-03-15T00:00:00+08:00',
  until: '2026-03-16T00:00:00+08:00',
  min_amount_minor: '',
  currency: '',
  max_hops: 4,
  max_paths: 20,
})

const searchName = reactive({ value: '张伟' })

function submitManual() {
  const id = manualId.value.trim()
  if (id) emit('open-case-id', id)
}

defineExpose({ traceForm, searchName: searchName })
</script>

<template>
  <main class="col detail">
    <div class="manual-open">
      <label>打开 case_id（跨租户演示）</label>
      <input v-model="manualId.value" placeholder="case-1" />
      <button type="button" @click="submitManual">打开</button>
    </div>

    <template v-if="session.caseId && session.caseDoc">
      <section>
        <h2>卷宗 {{ session.caseId }}</h2>
        <p>
          状态 {{ session.caseDoc.state }} · 版本 {{ session.caseDoc.version }} · key
          {{ session.caseDoc.case_key || session.caseDoc.caseKey }}
        </p>
      </section>

      <section>
        <h3>证据</h3>
        <table v-if="session.caseDoc.evidence?.length">
          <thead>
            <tr>
              <th>id</th>
              <th>kind</th>
              <th>status</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="ev in session.caseDoc.evidence" :key="ev.evidence_id || ev.evidenceId">
              <td>{{ ev.evidence_id || ev.evidenceId }}</td>
              <td>{{ ev.kind }}</td>
              <td>{{ ev.status }}</td>
            </tr>
          </tbody>
        </table>
        <p v-else class="muted">无证据</p>
      </section>

      <section>
        <h3>
          图 · 节点
          <span v-if="session.graphTruncated" class="warn">结果被截断</span>
        </h3>
        <table v-if="session.graph?.nodes?.length">
          <thead>
            <tr>
              <th>id</th>
              <th>kind</th>
              <th>label</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="n in session.graph.nodes" :key="n.id">
              <td>{{ n.id }}</td>
              <td>{{ n.kind }}</td>
              <td>{{ n.label }}</td>
            </tr>
          </tbody>
        </table>
        <p v-else class="muted">无节点</p>
      </section>

      <section>
        <h3>图 · 边</h3>
        <table v-if="session.graph?.edges?.length">
          <thead>
            <tr>
              <th>from</th>
              <th>to</th>
              <th>txn</th>
              <th>amount</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="e in session.graph.edges" :key="e.id">
              <td>{{ e.from }}</td>
              <td>{{ e.to }}</td>
              <td>{{ e.txn_id || e.txnId }}</td>
              <td>{{ formatMoney(e.amount_minor ?? e.amountMinor, e.currency) }}</td>
            </tr>
          </tbody>
        </table>
        <p v-else class="muted">无边</p>
      </section>

      <section>
        <h3>
          资金路径
          <span v-if="session.pathsTruncated" class="warn">结果被截断</span>
        </h3>
        <div class="form trace">
          <label>from <input v-model="traceForm.from_account" /></label>
          <label>to <input v-model="traceForm.to_account" /></label>
          <label>since <input v-model="traceForm.since" /></label>
          <label>until <input v-model="traceForm.until" /></label>
          <label>max_hops <input v-model.number="traceForm.max_hops" type="number" /></label>
        </div>
        <table v-if="session.paths.length">
          <tbody>
            <tr v-for="(p, i) in session.paths" :key="i">
              <td>{{ (p.txn_ids || p.txnIds || []).join(' → ') }}</td>
            </tr>
          </tbody>
        </table>
        <p v-else class="muted">尚无路径结果</p>
      </section>

      <section>
        <h3>Radix 检索</h3>
        <label>
          姓名
          <input v-model="searchName.value" />
        </label>
        <table v-if="session.hits.length">
          <thead>
            <tr>
              <th>hit</th>
              <th>title</th>
              <th>kind</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="h in session.hits" :key="h.hit_id || h.hitId">
              <td>{{ h.hit_id || h.hitId }}</td>
              <td>{{ h.title }}</td>
              <td>{{ h.kind }}</td>
            </tr>
          </tbody>
        </table>
      </section>
    </template>

    <p v-else-if="session.error && !session.caseDoc" class="forbidden">
      {{ session.error }}
    </p>
    <p v-else class="muted">请从左侧选择案件，或输入 case_id</p>
  </main>
</template>

<style scoped>
.col {
  padding: 0.75rem;
  overflow: auto;
  flex: 1;
}
table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.85rem;
}
th,
td {
  border: 1px solid #ddd;
  padding: 0.25rem 0.4rem;
  text-align: left;
}
.muted {
  color: #666;
}
.warn {
  color: #a60;
  font-size: 0.85rem;
}
.manual-open {
  display: flex;
  gap: 0.5rem;
  align-items: center;
  margin-bottom: 1rem;
  flex-wrap: wrap;
}
.trace {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
  gap: 0.5rem;
  margin-bottom: 0.5rem;
}
.trace input {
  width: 100%;
}
.forbidden {
  color: #a00;
}
</style>