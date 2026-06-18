<template>
  <div class="h-full overflow-y-auto bg-canvas [scrollbar-gutter:stable]">
    <div class="max-w-[820px] mx-auto px-4 py-8 sm:px-6 sm:py-12">
      <NuxtLink
        to="/"
        class="inline-flex items-center gap-1.5 text-sm text-ink-muted hover:text-ink mb-6 transition-colors"
      >
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="15 18 9 12 15 6" />
        </svg>
        На главную
      </NuxtLink>
      <article class="legal-content" v-html="html" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { marked } from 'marked'
import offerMd from '~/assets/legal/offer.md?raw'
import privacyMd from '~/assets/legal/privacy.md?raw'
import consentMd from '~/assets/legal/consent.md?raw'

const route = useRoute()

const docs: Record<string, { title: string; md: string }> = {
  offer: { title: 'Договор-оферта — LegalBot AI', md: offerMd },
  privacy: { title: 'Политика конфиденциальности — LegalBot AI', md: privacyMd },
  consent: { title: 'Согласие на обработку персональных данных — LegalBot AI', md: consentMd },
}

const current = computed(() => docs[String(route.params.doc)])

// Неизвестный документ — уводим на главную (а не показываем пустую страницу).
if (!current.value) {
  await navigateTo('/', { replace: true })
}

const html = computed(() =>
  current.value ? (marked.parse(current.value.md, { async: false }) as string) : '',
)

useHead(() => ({ title: current.value?.title ?? 'Документы — LegalBot AI' }))
</script>

<style scoped>
.legal-content {
  color: var(--text-primary);
  font-size: 15px;
  line-height: 1.7;
}
.legal-content :deep(h1) {
  font-family: var(--font-display);
  font-size: 26px;
  font-weight: 700;
  letter-spacing: -0.012em;
  margin: 0 0 20px;
}
.legal-content :deep(h2) {
  font-size: 19px;
  font-weight: 700;
  margin: 32px 0 12px;
  padding-top: 8px;
}
.legal-content :deep(h3) {
  font-size: 16px;
  font-weight: 600;
  margin: 22px 0 8px;
}
.legal-content :deep(p) {
  margin: 0 0 12px;
}
.legal-content :deep(ul),
.legal-content :deep(ol) {
  margin: 0 0 12px;
  padding-left: 22px;
}
.legal-content :deep(li) {
  margin: 4px 0;
}
.legal-content :deep(a) {
  color: var(--accent);
  text-decoration: underline;
  text-underline-offset: 2px;
}
.legal-content :deep(strong) {
  font-weight: 600;
  color: var(--text-primary);
}
.legal-content :deep(em) {
  color: var(--text-tertiary);
  font-style: normal;
  font-size: 13px;
}
.legal-content :deep(hr) {
  border: none;
  border-top: 1px solid var(--border);
  margin: 24px 0;
}
.legal-content :deep(table) {
  width: 100%;
  border-collapse: collapse;
  margin: 12px 0 18px;
  font-size: 13.5px;
}
.legal-content :deep(th),
.legal-content :deep(td) {
  border: 1px solid var(--border);
  padding: 7px 10px;
  text-align: left;
  vertical-align: top;
}
.legal-content :deep(th) {
  background: var(--bg-raised);
  font-weight: 600;
}
</style>
