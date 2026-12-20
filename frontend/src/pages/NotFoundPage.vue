<script setup lang="ts">
import { RouterLink } from 'vue-router'
</script>

<template>
  <main class="not-found">
    <section class="panel">
      <h1>404 - Không tìm thấy trang</h1>
      <p>Đường dẫn bạn truy cập không tồn tại.</p>
      <RouterLink to="/">Quay về trang chủ</RouterLink>
    </section>
  </main>
</template>

<style scoped>
.not-found {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.panel {
  width: 100%;
  max-width: 400px;
  background: var(--surface);
  border: 1px solid var(--border-color);
  padding: 28px;
}

h1 {
  margin: 0 0 8px;
  font-size: 20px;
}

p {
  margin: 0 0 16px;
  color: var(--text-muted);
  font-size: 14px;
}
</style>
