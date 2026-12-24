<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useFilesStore } from '@/stores/files'
import type { FileMetadata } from '@/types/file'
import { resolvePreviewKind } from '@/utils/file-preview'

const props = defineProps<{
  file: FileMetadata
}>()

const emit = defineEmits<{
  click: [file: FileMetadata]
}>()

const filesStore = useFilesStore()

const objectUrl = ref('')
const loading = ref(true)
const error = ref(false)

let requestId = 0

function cleanup() {
  if (objectUrl.value) {
    URL.revokeObjectURL(objectUrl.value)
    objectUrl.value = ''
  }
}

watch(
  () => props.file.file_id,
  async (fileId) => {
    const currentRequest = ++requestId

    cleanup()
    loading.value = true
    error.value = false

    try {
      const { blob, contentType } = await filesStore.loadPreview(fileId)

      if (currentRequest !== requestId) return

      const kind = resolvePreviewKind(contentType || props.file.mime_type)

      if (kind !== 'image') {
        throw new Error('Preview response is not an allowed image.')
      }

      objectUrl.value = URL.createObjectURL(blob)
    } catch {
      if (currentRequest === requestId) {
        error.value = true
      }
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
  <button
    type="button"
    class="thumbnail"
    :aria-label="`Preview image ${file.original_name}`"
    :disabled="loading || error || !objectUrl"
    @click="emit('click', file)"
  >
    <img
      v-if="objectUrl"
      :src="objectUrl"
      :alt="file.original_name"
      class="thumbnail-image"
    />

    <span v-else-if="loading" class="thumbnail-placeholder">…</span>

    <span v-else class="thumbnail-placeholder">No preview</span>
  </button>
</template>

<style scoped>
.thumbnail {
  width: 58px;
  height: 42px;
  padding: 0;
  overflow: hidden;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  background: var(--surface-muted);
  border: 1px solid var(--line);
  border-radius: 2px;
  cursor: pointer;
}

.thumbnail:hover:not(:disabled) {
  border-color: var(--moss);
}

.thumbnail:disabled {
  cursor: default;
}

.thumbnail-image {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.thumbnail-placeholder {
  padding: 3px;
  color: var(--ink-muted);
  font-size: 0.75rem;
  line-height: 1.15;
  text-align: center;
}
</style>
