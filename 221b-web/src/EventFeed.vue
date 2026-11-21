<script setup>
import { session } from './session.js'
</script>

<template>
  <aside class="col feed">
    <h2>Copilot / 事件流</h2>
    <p class="status">{{ session.sseStatus || '未连接' }}</p>
    <p v-if="session.chatText" class="bubble">{{ session.chatText }}</p>
    <ul>
      <li v-for="(ev, i) in session.events" :key="i" class="event-line">
        <template v-if="ev._kind === 'system'">
          <span :class="ev.tone">{{ ev.text }}</span>
        </template>
        <template v-else>
          {{ ev.seq }} · {{ ev.type }} · {{ ev.payload_json }}
        </template>
      </li>
    </ul>
  </aside>
</template>

<style scoped>
.col {
  padding: 0.75rem;
  border-left: 1px solid #ddd;
  overflow: auto;
  min-width: 220px;
}
.status {
  font-size: 0.85rem;
  color: #444;
}
.bubble {
  background: #eef;
  padding: 0.5rem;
  border-radius: 6px;
  white-space: pre-wrap;
}
.event-line {
  font-size: 0.8rem;
  margin: 0.35rem 0;
  word-break: break-word;
}
.bad {
  color: #a00;
}
.good {
  color: #060;
}
</style>