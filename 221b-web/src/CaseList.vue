<script setup>
import { session } from './session.js'

const emit = defineEmits(['select'])

function pick(c) {
  const id = c.case_id || c.caseId
  emit('select', id)
}
</script>

<template>
  <aside class="col list">
    <h2>案件列表</h2>
    <p v-if="!session.cases.length" class="muted">无案件或无权列表</p>
    <ul>
      <li
        v-for="c in session.cases"
        :key="c.case_id || c.caseId"
        :class="{ active: (c.case_id || c.caseId) === session.caseId }"
      >
        <button type="button" @click="pick(c)">
          {{ c.case_id || c.caseId }}
          <span class="state">{{ c.state }}</span>
        </button>
      </li>
    </ul>
  </aside>
</template>

<style scoped>
.col {
  padding: 0.75rem;
  border-right: 1px solid #ddd;
  overflow: auto;
}
ul {
  list-style: none;
  margin: 0;
  padding: 0;
}
li button {
  width: 100%;
  text-align: left;
  border: 1px solid transparent;
  background: transparent;
  padding: 0.4rem;
}
li.active button {
  background: #e8f0fe;
  border-color: #1a4d8f;
}
.state {
  display: block;
  font-size: 0.75rem;
  color: #666;
}
.muted {
  color: #666;
  font-size: 0.9rem;
}
</style>