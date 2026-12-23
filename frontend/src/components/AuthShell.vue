<script setup lang="ts">
defineProps<{
  heading: string
  lede?: string
  asideTitle?: string
  asideText?: string
}>()
</script>

<template>
  <main class="auth-shell">
    <aside class="auth-aside">
      <div class="auth-brand">
        <span class="auth-brand-mark" aria-hidden="true">P</span>
        <span class="auth-brand-text">
          <strong>PES</strong>
          <span>Personal Encrypted Storage</span>
        </span>
      </div>

      <div class="auth-aside-copy">
        <h2>{{ asideTitle ?? 'A private archive, sealed for one.' }}</h2>
        <p>
          {{
            asideText ??
            'Every account holds its own encrypted Vault. Files stay unreadable at rest, and access is scoped to the person who owns them.'
          }}
        </p>
      </div>

      <div class="auth-aside-mark">
        <span>Encrypted at rest</span>
        <span>Per-user Vault</span>
      </div>
    </aside>

    <section class="auth-main">
      <div class="auth-card">
        <h1 class="auth-card-title">{{ heading }}</h1>
        <p v-if="lede" class="auth-card-lede">{{ lede }}</p>
        <slot />
      </div>
    </section>
  </main>
</template>
