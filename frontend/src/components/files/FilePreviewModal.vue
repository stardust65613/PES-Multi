<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
import { useFilesStore } from '@/stores/files'
import type { FileMetadata } from '@/types/file'
import { resolvePreviewKind, type PreviewKind } from '@/utils/file-preview'

const props = defineProps<{
  file: FileMetadata | null
}>()

const emit = defineEmits<{
  close: []
  download: [file: FileMetadata]
  delete: [file: FileMetadata]
}>()

const filesStore = useFilesStore()
const closeButton = ref<HTMLButtonElement | null>(null)

const loading = ref(false)
const errorMessage = ref('')
const objectUrl = ref('')
const textContent = ref('')
const kind = ref<PreviewKind>('unsupported')

let requestId = 0

function cleanup() {
  if (objectUrl.value) {
    URL.revokeObjectURL(objectUrl.value)
    objectUrl.value = ''
  }

  textContent.value = ''
  errorMessage.value = ''
  kind.value = 'unsupported'
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    emit('close')
  }
}

watch(
  () => props.file?.file_id,
  async (fileId) => {
    const currentRequest = ++requestId

    cleanup()
    loading.value = false

    const target = props.file
    if (!fileId || !target) {
      window.removeEventListener('keydown', handleKeydown)
      document.body.style.overflow = ''
      return
    }

    window.addEventListener('keydown', handleKeydown)
    document.body.style.overflow = 'hidden'
    await nextTick()
    closeButton.value?.focus()

    loading.value = true

    try {
      const { blob, contentType } = await filesStore.loadPreview(fileId)

      if (currentRequest !== requestId) return

      const resolved = resolvePreviewKind(contentType || target.mime_type)
      kind.value = resolved

      if (resolved === 'image' || resolved === 'video' || resolved === 'pdf') {
        objectUrl.value = URL.createObjectURL(blob)
      } else if (resolved === 'text') {
        textContent.value = await blob.text()
      }
    } catch (err) {
      if (currentRequest !== requestId) return

      errorMessage.value =
        err instanceof Error ? err.message : 'Could not load this preview.'
    } finally {
      if (currentRequest === requestId) {
        loading.value = false
      }
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  requestId++
  cleanup()
  window.removeEventListener('keydown', handleKeydown)
  document.body.style.overflow = ''
})
</script>

<template>
  <Teleport to="body">
    <div
      v-if="file"
      class="preview-backdrop"
      role="dialog"
      aria-modal="true"
      aria-labelledby="preview-title"
      @click.self="emit('close')"
    >
      <div class="preview-dialog">
        <header class="preview-head">
          <div class="preview-title-wrap">
            <h2 id="preview-title" class="preview-title">{{ file.original_name }}</h2>
            <span class="cell-mono">{{ file.mime_type }}</span>
          </div>

          <button
            ref="closeButton"
            type="button"
            class="btn btn-icon"
            aria-label="Close preview"
            @click="emit('close')"
          >
            <ArchiveIcon name="close" :size="18" />
          </button>
        </header>

        <div class="preview-body">
          <p v-if="loading" class="hint" role="status">Loading preview…</p>

          <p v-else-if="errorMessage" class="form-error preview-error" role="alert">
            <ArchiveIcon name="alert" :size="16" />
            <span>{{ errorMessage }}</span>
          </p>

          <img
            v-else-if="kind === 'image' && objectUrl"
            :src="objectUrl"
            :alt="file.original_name"
            class="preview-image"
          />

          <video
            v-else-if="kind === 'video' && objectUrl"
            :src="objectUrl"
            controls
            playsinline
            class="preview-media"
          />

          <iframe
            v-else-if="kind === 'pdf' && objectUrl"
            :src="objectUrl"
            :title="file.original_name"
            class="preview-frame"
          />

          <pre v-else-if="kind === 'text'" class="preview-text">{{ textContent }}</pre>

          <div v-else class="preview-unsupported">
            <ArchiveIcon name="files" :size="30" />
            <strong>Preview is not available for this format.</strong>
            <p class="hint">
              {{ file.mime_type }} is not on the safe preview allowlist. Download the
              file to open it locally.
            </p>
            <button
              type="button"
              class="btn btn-primary"
              @click="emit('download', file)"
            >
              <ArchiveIcon name="download" :size="16" />
              Download file
            </button>
          </div>
        </div>

        <footer class="preview-foot">
          <span class="cell-mono">{{ file.file_id }}</span>
          <div class="preview-actions">
            <button
              type="button"
              class="btn btn-sm"
              @click="emit('download', file)"
            >
              <ArchiveIcon name="download" :size="14" />
              Download
            </button>
            <button
              type="button"
              class="btn btn-sm btn-outline-danger"
              @click="emit('delete', file)"
            >
              <ArchiveIcon name="trash" :size="14" />
              Delete
            </button>
          </div>
        </footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.preview-backdrop {
  position: fixed;
  inset: 0;
  z-index: 80;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  background: rgba(21, 20, 16, 0.72);
  backdrop-filter: blur(3px);
}

.preview-dialog {
  width: 100%;
  max-width: 1040px;
  max-height: 92vh;
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-md);
  box-shadow: 0 24px 70px rgba(0, 0, 0, 0.36);
  animation: card-rise 240ms var(--ease-out) both;
  overflow: hidden;
}

.preview-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 14px 18px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-raised);
}

.preview-title-wrap {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.preview-title {
  font-size: 1.1rem;
  overflow-wrap: anywhere;
}

.preview-body {
  padding: 18px;
  overflow: auto;
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 160px;
  background: var(--paper);
}

.preview-image {
  display: block;
  max-width: 100%;
  max-height: 68vh;
  width: auto;
  height: auto;
  object-fit: contain;
  border: 1px solid var(--line);
}

.preview-media {
  max-width: 100%;
  max-height: 68vh;
}

.preview-frame {
  width: 100%;
  height: 68vh;
  border: 1px solid var(--line);
  background: #fff;
}

.preview-text {
  width: 100%;
  margin: 0;
  padding: 14px;
  background: var(--surface-raised);
  border: 1px solid var(--line);
  white-space: pre-wrap;
  word-break: break-word;
  font-family: var(--font-mono);
  font-size: 0.82rem;
  line-height: 1.55;
}

.preview-error {
  margin: 0;
}

.preview-unsupported {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 28px;
  text-align: center;
  color: var(--ink-muted);
}

.preview-unsupported strong {
  font-family: var(--font-display);
  font-size: 1.1rem;
  color: var(--ink);
}

.preview-unsupported .hint {
  max-width: 46ch;
  margin-bottom: 6px;
}

.preview-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 12px 18px;
  border-top: 1px solid var(--line);
  background: var(--surface-raised);
}

.preview-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

@media (max-width: 560px) {
  .preview-backdrop {
    padding: 0;
  }

  .preview-dialog {
    max-height: 100vh;
    height: 100%;
    border-radius: 0;
  }
}
</style>
