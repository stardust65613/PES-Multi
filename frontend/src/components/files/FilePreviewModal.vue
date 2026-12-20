<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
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

watch(
  () => props.file?.file_id,
  async (fileId) => {
    const currentRequest = ++requestId

    cleanup()
    loading.value = false

    const target = props.file
    if (!fileId || !target) return

    loading.value = true

    try {
      const { blob, contentType } = await filesStore.loadPreview(fileId)

      if (currentRequest !== requestId) return

      const resolved = resolvePreviewKind(contentType || target.mime_type)
      kind.value = resolved

      if (
        resolved === 'image' ||
        resolved === 'video' ||
        resolved === 'pdf'
      ) {
        objectUrl.value = URL.createObjectURL(blob)
      } else if (resolved === 'text') {
        textContent.value = await blob.text()
      }
    } catch (err) {
      if (currentRequest !== requestId) return

      errorMessage.value =
        err instanceof Error ? err.message : 'Không thể xem trước file.'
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
})
</script>

<template>
  <div
    v-if="file"
    class="backdrop"
    role="dialog"
    aria-modal="true"
    @click.self="emit('close')"
  >
    <div class="dialog">
      <div class="dialog-head">
        <strong class="file-name">{{ file.original_name }}</strong>

        <button type="button" class="btn" @click="emit('close')">
          Đóng
        </button>
      </div>

      <div class="dialog-body">
        <p v-if="loading" class="muted">
          Đang tải nội dung preview...
        </p>

        <p v-else-if="errorMessage" class="err">
          {{ errorMessage }}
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

        <div v-else class="unsupported">
          <p class="muted">
            Định dạng ({{ file.mime_type }}) không nằm trong danh sách hỗ trợ preview an toàn.
          </p>

          <button
            type="button"
            class="btn-primary"
            @click="filesStore.download(file)"
          >
            Tải file xuống
          </button>
        </div>
      </div>

      <div
        v-if="kind === 'image' && objectUrl && !loading"
        class="dialog-footer"
      >
        <button
          type="button"
          class="btn-primary"
          @click="emit('download', file)"
        >
          Download
        </button>

        <button
          type="button"
          class="btn-danger"
          @click="emit('delete', file)"
        >
          Delete
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.backdrop {
  position: fixed;
  inset: 0;
  background: rgba(15, 23, 42, 0.65);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  z-index: 50;
}

.dialog {
  width: 100%;
  max-width: 1000px;
  max-height: 92vh;
  background: var(--surface);
  border: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
}

.dialog-head {
  padding: 12px 16px;
  border-bottom: 1px solid var(--border-color);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.file-name {
  min-width: 0;
  overflow-wrap: anywhere;
}

.dialog-body {
  padding: 16px;
  overflow: auto;
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 120px;
}

.preview-image {
  display: block;
  max-width: 100%;
  max-height: 72vh;
  width: auto;
  height: auto;
  object-fit: contain;
}

.preview-media {
  max-width: 100%;
  max-height: 68vh;
}

.preview-frame {
  width: 100%;
  height: 65vh;
  border: 1px solid var(--border-subtle);
}

.preview-text {
  width: 100%;
  margin: 0;
  padding: 12px;
  background: var(--surface-muted);
  border: 1px solid var(--border-subtle);
  white-space: pre-wrap;
  word-break: break-word;
  font-size: 13px;
}

.unsupported {
  text-align: center;
}

.dialog-footer {
  padding: 12px 16px;
  border-top: 1px solid var(--border-color);
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.btn,
.btn-primary,
.btn-danger {
  padding: 7px 14px;
  border: 1px solid var(--border-color);
  cursor: pointer;
}

.btn {
  background: var(--surface);
}

.btn-primary {
  background: var(--accent);
  color: var(--button-text);
  border-color: var(--accent);
}

.btn-danger {
  background: var(--surface);
  color: var(--danger);
  border-color: var(--danger);
}

.muted {
  color: var(--text-muted);
  font-size: 14px;
}

.err {
  color: var(--danger);
  font-size: 13px;
}
</style>