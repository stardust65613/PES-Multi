<script setup lang="ts">
import { RouterLink } from 'vue-router'
import ArchiveIcon from '@shared/ArchiveIcon.vue'
</script>

<template>
  <main class="not-found">
    <section class="not-found-card">
      <span class="not-found-code">404</span>
      <h1>This shelf is empty</h1>
      <p class="page-lede">
        The page you requested does not exist or is not part of this archive.
      </p>
      <RouterLink class="btn btn-primary" to="/">
        <ArchiveIcon name="archive" :size="16" />
        Return to overview
      </RouterLink>
    </section>
  </main>
</template>

<style scoped>
.not-found {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 24px;
}

.not-found-card {
  width: 100%;
  max-width: 440px;
  padding: 32px;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-paper);
}

.not-found-code {
  display: inline-block;
  margin-bottom: 12px;
  padding: 2px 9px;
  border: 1px solid var(--brass);
  color: var(--brass);
  font-family: var(--font-mono);
  font-size: 0.78rem;
  letter-spacing: 0.12em;
}

h1 {
  font-size: 1.9rem;
  margin-bottom: 8px;
}

.not-found .btn {
  margin-top: 22px;
}
</style>
