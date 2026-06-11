<template>
  <div class="h-full flex items-center justify-center bg-canvas px-6">
    <div class="max-w-[440px] w-full bg-panel border border-rim rounded-xl p-8 text-center">
      <!-- Проверяем оплату -->
      <template v-if="state === 'checking'">
        <div class="w-10 h-10 mx-auto mb-4 border-2 border-brand border-t-transparent rounded-full animate-spin" />
        <h1 class="text-lg font-bold text-ink mb-2">Проверяем оплату…</h1>
        <p class="text-sm text-ink-muted">Это занимает несколько секунд</p>
      </template>

      <!-- Успех -->
      <template v-else-if="state === 'paid'">
        <div class="w-12 h-12 mx-auto mb-4 rounded-full bg-ok/10 flex items-center justify-center text-ok text-2xl font-bold">✓</div>
        <h1 class="text-lg font-bold text-ink mb-2">Подписка оформлена</h1>
        <p class="text-sm text-ink-muted mb-6">
          Оплата прошла успешно. Лимиты уже обновлены.
        </p>
        <div class="flex gap-3 justify-center">
          <NuxtLink to="/analyze" class="px-5 py-2.5 rounded-lg bg-brand text-white text-sm font-semibold hover:opacity-90">
            К работе
          </NuxtLink>
          <NuxtLink to="/settings" class="px-5 py-2.5 rounded-lg border border-rim text-ink-muted text-sm font-medium hover:bg-raised">
            Настройки
          </NuxtLink>
        </div>
      </template>

      <!-- Отменён / отклонён -->
      <template v-else-if="state === 'canceled'">
        <div class="w-12 h-12 mx-auto mb-4 rounded-full bg-danger/10 flex items-center justify-center text-danger text-2xl font-bold">✕</div>
        <h1 class="text-lg font-bold text-ink mb-2">Оплата не прошла</h1>
        <p class="text-sm text-ink-muted mb-6">
          Платёж был отменён или отклонён банком. Деньги не списаны.
        </p>
        <NuxtLink to="/subscription" class="inline-block px-5 py-2.5 rounded-lg bg-brand text-white text-sm font-semibold hover:opacity-90">
          Попробовать снова
        </NuxtLink>
      </template>

      <!-- Таймаут поллинга -->
      <template v-else>
        <div class="w-12 h-12 mx-auto mb-4 rounded-full bg-raised flex items-center justify-center text-ink-faint text-2xl">⏳</div>
        <h1 class="text-lg font-bold text-ink mb-2">Платёж ещё обрабатывается</h1>
        <p class="text-sm text-ink-muted mb-6">
          Банк пока не подтвердил оплату. Статус обновится автоматически —
          проверьте историю платежей через пару минут.
        </p>
        <NuxtLink to="/settings" class="inline-block px-5 py-2.5 rounded-lg border border-rim text-ink-muted text-sm font-medium hover:bg-raised">
          История платежей
        </NuxtLink>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { usePayment } from '~/composables/usePayment'

useHead({ title: 'Оплата' })

const route = useRoute()
const { fetchPaymentStatus } = usePayment()
const { refresh } = useBilling()

type State = 'checking' | 'paid' | 'canceled' | 'timeout'
const state = ref<State>('checking')

const POLL_INTERVAL_MS = 2000
const POLL_TIMEOUT_MS = 60000

let timer: ReturnType<typeof setTimeout> | null = null
let stopped = false

async function poll(invoiceId: string, startedAt: number) {
  if (stopped) return
  try {
    const status = await fetchPaymentStatus(invoiceId)
    if (status.status === 'paid') {
      state.value = 'paid'
      await refresh()
      return
    }
    if (status.status === 'canceled') {
      state.value = 'canceled'
      return
    }
  } catch {
    // сетевые сбои не прерывают поллинг — попробуем в следующем тике
  }
  if (Date.now() - startedAt >= POLL_TIMEOUT_MS) {
    state.value = 'timeout'
    return
  }
  timer = setTimeout(() => poll(invoiceId, startedAt), POLL_INTERVAL_MS)
}

onMounted(() => {
  const invoiceId = route.query.invoice_id
  if (typeof invoiceId !== 'string' || !invoiceId) {
    navigateTo('/subscription', { replace: true })
    return
  }
  poll(invoiceId, Date.now())
})

onUnmounted(() => {
  stopped = true
  if (timer) clearTimeout(timer)
})
</script>
