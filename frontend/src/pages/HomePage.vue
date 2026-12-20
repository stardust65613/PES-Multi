<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { checkHealth } from '@/services/api'

type HealthStatus = 'checking' | 'connected' | 'disconnected'

const status = ref<HealthStatus>('checking')
const errorMessage = ref('')

async function fetchHealth() {
  status.value = 'checking'
  errorMessage.value = ''

  try {
    const result = await checkHealth()

    if (result.status !== 'ok') {
      throw new Error('Unexpected health response')
    }

    status.value = 'connected'
  } catch (error) {
    status.value = 'disconnected'
    errorMessage.value =
      error instanceof Error ? error.message : 'Unknown error'
  }
}

onMounted(fetchHealth)
</script>

<template>
  <main class="dashboard">
    <header class="header">
      <div>
        <h1>PES</h1>
        <p>Personal Encrypted Storage</p>
      </div>

      <span class="badge">MVP</span>
    </header>

    <section class="welcome">
      <h2>Welcome to PES</h2>
      <p>Your personal encrypted storage system.</p>
    </section>

    <section class="status-card">
      <div>
        <h3>Backend Connection</h3>

        <p v-if="status === 'checking'">
          Checking connection...
        </p>

        <p v-else-if="status === 'connected'">
          Backend is running normally.
        </p>

        <p v-else>
          Unable to connect to backend.
        </p>

        <small v-if="errorMessage">
          {{ errorMessage }}
        </small>
      </div>

      <span class="status" :class="status">
        {{ status }}
      </span>
    </section>

    <button
      type="button"
      :disabled="status === 'checking'"
      @click="fetchHealth"
    >
      Check connection
    </button>
  </main>
</template>

<style scoped>
.dashboard {
  max-width: 900px;
  margin: 0 auto;
  padding: 48px 24px;
}

.header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-bottom: 24px;
  border-bottom: 1px solid var(--border-color);
}

.header h1 {
  margin: 0;
  font-size: 28px;
}

.header p,
.welcome p {
  color: var(--text-muted);
}

.badge {
  padding: 5px 12px;
  border-radius: 6px;
  background: var(--surface);
  font-size: 12px;
}

.welcome {
  margin: 48px 0 32px;
}

.status-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 24px;
  border: 1px solid var(--border-color);
  border-radius: 12px;
  background: var(--surface);
}

.status-card h3 {
  margin-top: 0;
}

.status {
  font-size: 13px;
  font-weight: 600;
}

.connected {
  color: #16a34a;
}

.disconnected {
  color: #dc2626;
}

.checking {
  color: #ca8a04;
}

small {
  display: block;
  margin-top: 8px;
  color: #dc2626;
}

button {
  margin-top: 20px;
  padding: 10px 16px;
  border: none;
  border-radius: 8px;
  background: var(--text-color);
  color: var(--button-text);
  cursor: pointer;
}

button:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
</style>
