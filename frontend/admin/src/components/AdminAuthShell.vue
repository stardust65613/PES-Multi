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
          <span>Admin ledger</span>
        </span>
      </div>

      <div class="auth-aside-copy">
        <h2>{{ asideTitle ?? 'Govern accounts, not private files.' }}</h2>
        <p>
          {{
            asideText ??
            'The Admin ledger manages users, one-time invitations, and safe audit records. Every Vault and its files remain private to its owner.'
          }}
        </p>
      </div>

      <div class="auth-aside-mark">
        <span>Accounts &amp; invitations</span>
        <span>No Vault bypass</span>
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