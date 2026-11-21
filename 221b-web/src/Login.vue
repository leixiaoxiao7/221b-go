<script setup>
import { onMounted, ref } from 'vue'
import { PERSONAS } from './personas.js'
import * as api from './api.js'
import { saveToken } from './session.js'

const emit = defineEmits(['logged-in'])

const pasted = ref('')
const loginError = ref('')
const apiStatus = ref('检查中…')
const devLoginMissing = ref(false)

onMounted(async () => {
  try {
    await api.healthz()
    apiStatus.value = 'API 可达'
  } catch {
    apiStatus.value = 'API 不可达（请启动 221b-go :8000）'
  }
})

async function loginPersona(p) {
  loginError.value = ''
  devLoginMissing.value = false
  try {
    const res = await api.devLogin({
      sub: p.sub,
      tenant: p.tenant,
      roles: p.roles,
    })
    saveToken(res.access_token)
    emit('logged-in')
  } catch (e) {
    if (e.status === 404 || e.status === 401) {
      devLoginMissing.value = true
    }
    loginError.value =
      e.message || 'dev/login 不可用，请粘贴 go run ./cmd/devtoken 输出的 JWT'
  }
}

function loginPasted() {
  loginError.value = ''
  const t = pasted.value.trim()
  if (!t) {
    loginError.value = '请粘贴 JWT'
    return
  }
  saveToken(t)
  emit('logged-in')
}
</script>

<template>
  <div class="login-card">
    <h1>221b 调查白板</h1>
    <p class="muted">登录页 · {{ apiStatus }}</p>

    <section>
      <h2>演示身份</h2>
      <div class="personas">
        <button
          v-for="p in PERSONAS"
          :key="p.id"
          type="button"
          @click="loginPersona(p)"
        >
          {{ p.label }}
        </button>
      </div>
      <p v-if="devLoginMissing" class="hint">
        未检测到 /dev/login，请设置 B221_DEV_LOGIN=1 或使用下方粘贴 JWT。
      </p>
    </section>

    <section>
      <h2>粘贴 JWT</h2>
      <textarea
        v-model="pasted"
        rows="4"
        placeholder="go run ./cmd/devtoken -sub alice -roles analyst,mlro -tenant bank-hk-01"
      />
      <button type="button" class="primary" @click="loginPasted">使用令牌登录</button>
    </section>

    <p v-if="loginError" class="error">{{ loginError }}</p>
  </div>
</template>

<style scoped>
.login-card {
  max-width: 520px;
  margin: 3rem auto;
  padding: 1.5rem 2rem;
  border: 1px solid #ccc;
  border-radius: 8px;
  background: #fafafa;
}
.muted {
  color: #555;
}
.personas {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
button {
  cursor: pointer;
  padding: 0.5rem 0.75rem;
}
button.primary {
  margin-top: 0.5rem;
  background: #1a4d8f;
  color: #fff;
  border: none;
  border-radius: 4px;
}
textarea {
  width: 100%;
  font-family: monospace;
  font-size: 0.85rem;
}
.error {
  color: #a00;
}
.hint {
  font-size: 0.9rem;
  color: #666;
}
</style>