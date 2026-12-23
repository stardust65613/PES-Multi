<script setup lang="ts">
withDefaults(
  defineProps<{
    name: string
    size?: number
  }>(),
  { size: 18 },
)
</script>

<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.6"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
    focusable="false"
  >
    <template v-if="name === 'archive'">
      <rect x="3" y="4" width="18" height="4" rx="0.5" />
      <path d="M5 8v11.5h14V8" />
      <path d="M9.5 12h5" />
    </template>
    <template v-else-if="name === 'files'">
      <path d="M6 3.5h8l4 4v13H6z" />
      <path d="M14 3.5v4h4" />
      <path d="M9 12h6M9 15.5h6" />
    </template>
    <template v-else-if="name === 'folder'">
      <path d="M3.5 7.5V19h17V8.5h-8l-2-2.5h-7z" />
    </template>
    <template v-else-if="name === 'activity'">
      <path d="M3.5 12h4l2.5-6 4 12 2.5-6h4" />
    </template>
    <template v-else-if="name === 'user'">
      <circle cx="12" cy="8" r="3.5" />
      <path d="M5 20c.6-4 3.2-6 7-6s6.4 2 7 6" />
    </template>
    <template v-else-if="name === 'users'">
      <circle cx="9" cy="8" r="3" />
      <path d="M3 19.5c.5-3.4 2.6-5.2 6-5.2s5.5 1.8 6 5.2" />
      <path d="M15.5 5.4a3 3 0 0 1 0 5.2" />
      <path d="M17 14.6c2.2.4 3.6 1.9 4 4.9" />
    </template>
    <template v-else-if="name === 'shield'">
      <path d="M12 3.5 5 6v5.4c0 4.3 2.8 7.5 7 9.1 4.2-1.6 7-4.8 7-9.1V6l-7-2.5z" />
      <path d="m9 12 2.2 2.2L15.5 10" />
    </template>
    <template v-else-if="name === 'logout'">
      <path d="M10 4H5.5v16H10" />
      <path d="M14 8l4 4-4 4" />
      <path d="M18 12H9" />
    </template>
    <template v-else-if="name === 'search'">
      <circle cx="10.5" cy="10.5" r="6" />
      <path d="m15 15 5 5" />
    </template>
    <template v-else-if="name === 'upload'">
      <path d="M12 16V4" />
      <path d="m7.5 8.5 4.5-4.5 4.5 4.5" />
      <path d="M4.5 15.5v4h15v-4" />
    </template>
    <template v-else-if="name === 'download'">
      <path d="M12 4v12" />
      <path d="m7.5 11.5 4.5 4.5 4.5-4.5" />
      <path d="M4.5 15.5v4h15v-4" />
    </template>
    <template v-else-if="name === 'trash'">
      <path d="M4.5 7h15" />
      <path d="M9.5 7V4.5h5V7" />
      <path d="M6.5 7l1 12.5h9l1-12.5" />
      <path d="M10 11v5M14 11v5" />
    </template>
    <template v-else-if="name === 'eye'">
      <path d="M2.5 12c2.4-4.2 5.6-6.2 9.5-6.2s7.1 2 9.5 6.2c-2.4 4.2-5.6 6.2-9.5 6.2s-7.1-2-9.5-6.2z" />
      <circle cx="12" cy="12" r="2.8" />
    </template>
    <template v-else-if="name === 'plus'">
      <path d="M12 5v14M5 12h14" />
    </template>
    <template v-else-if="name === 'copy'">
      <rect x="8" y="8" width="11" height="12" rx="1" />
      <path d="M16 8V4.5H5V16h3" />
    </template>
    <template v-else-if="name === 'check'">
      <path d="m4.5 12.5 5 5 10-11" />
    </template>
    <template v-else-if="name === 'close'">
      <path d="M6 6l12 12M18 6 6 18" />
    </template>
    <template v-else-if="name === 'lock'">
      <rect x="5" y="10.5" width="14" height="10" rx="1" />
      <path d="M8 10.5V8a4 4 0 0 1 8 0v2.5" />
    </template>
    <template v-else-if="name === 'unlock'">
      <rect x="5" y="10.5" width="14" height="10" rx="1" />
      <path d="M8 10.5V8a4 4 0 0 1 7.5-1.8" />
    </template>
    <template v-else-if="name === 'key'">
      <circle cx="8" cy="15" r="4" />
      <path d="m11 12 8-8M16 7l2.5 2.5M13.5 9.5 16 12" />
    </template>
    <template v-else-if="name === 'clock'">
      <circle cx="12" cy="12" r="8.5" />
      <path d="M12 7.5V12l3 2" />
    </template>
    <template v-else-if="name === 'alert'">
      <path d="M12 4 3.5 19h17L12 4z" />
      <path d="M12 9.5v4.5M12 16.5v.4" />
    </template>
    <template v-else-if="name === 'arrow-right'">
      <path d="M4.5 12h15M14 6.5 19.5 12 14 17.5" />
    </template>
    <template v-else-if="name === 'chevron-left'">
      <path d="m14.5 6-6 6 6 6" />
    </template>
    <template v-else-if="name === 'chevron-right'">
      <path d="m9.5 6 6 6-6 6" />
    </template>
    <template v-else-if="name === 'menu'">
      <path d="M4 7h16M4 12h16M4 17h16" />
    </template>
    <template v-else-if="name === 'refresh'">
      <path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3" />
      <path d="M19.5 4.5v4h-4" />
    </template>
    <template v-else-if="name === 'ban'">
      <circle cx="12" cy="12" r="8.5" />
      <path d="m6 6 12 12" />
    </template>
    <template v-else-if="name === 'send'">
      <path d="M20.5 3.5 9.5 14.5" />
      <path d="M20.5 3.5 14 20.5l-4.5-6-6-4.5 17-6.5z" />
    </template>
    <template v-else-if="name === 'edit'">
      <path d="M4 20h4l10.5-10.5-4-4L4 16v4z" />
      <path d="m13 7 4 4" />
    </template>
    <template v-else>
      <circle cx="12" cy="12" r="8.5" />
    </template>
  </svg>
</template>
