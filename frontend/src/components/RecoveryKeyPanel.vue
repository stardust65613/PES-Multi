<script setup lang="ts">
import { ref } from 'vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'

const props = defineProps<{
  recoveryKey: string
  message: string
}>()

const emit = defineEmits<{
  continue: []
  error: [message: string]
}>()

const saved = ref(false)
const copied = ref(false)
const localError = ref('')

async function copyKey() {
  localError.value = ''
  try {
    await navigator.clipboard.writeText(props.recoveryKey)
    copied.value = true
  } catch {
    localError.value =
      'Copy failed. Select the Recovery Key above and copy it manually.'
    emit('error', localError.value)
  }
}

function handleContinue() {
  if (!saved.value) {
    localError.value = 'Confirm that you have stored the Recovery Key safely.'
    return
  }
  emit('continue')
}
</script>

<template>
  <div class="recovery-step">
    <div class="alert alert-warning">
      <ArchiveIcon name="alert" :size="18" />
      <div>
        <strong>Shown once.</strong>
        Store this Recovery Key offline in a safe place. Anyone with your username
        and this key can reset your password.
      </div>
    </div>

    <label class="label key-label" for="recovery-key-output">
      Recovery Key
    </label>
    <div class="secret-box" id="recovery-key-output" role="textbox" readonly>
      {{ recoveryKey }}
    </div>

    <div class="key-actions">
      <button type="button" class="btn" @click="copyKey">
        <ArchiveIcon :name="copied ? 'check' : 'copy'" :size="16" />
        {{ copied ? 'Copied' : 'Copy Recovery Key' }}
      </button>
    </div>

    <label class="checkbox-row">
      <input v-model="saved" type="checkbox" />
      <span>I have saved this Recovery Key somewhere safe.</span>
    </label>

    <p v-if="localError" class="form-error">{{ localError }}</p>

    <button
      type="button"
      class="btn btn-primary btn-block"
      :disabled="!saved"
      @click="handleContinue"
    >
      Continue to sign in
      <ArchiveIcon name="arrow-right" :size="16" />
    </button>
  </div>
</template>

<style scoped>
.key-label {
  display: block;
  margin: 18px 0 6px;
}

.key-actions {
  margin-top: 12px;
}

.recovery-step {
  animation: card-rise 320ms var(--ease-out) both;
}
</style>
