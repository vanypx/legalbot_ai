<template>
  <div class="h-full overflow-y-auto bg-canvas px-6 py-12">
    <div class="max-w-[880px] mx-auto text-center">
      <h1 class="text-3xl font-bold text-ink mb-2">Тарифные планы</h1>
      <p class="text-[16px] text-ink-muted mb-10">Выберите подходящий план для вашей работы</p>

      <div v-if="loading" class="py-16 text-ink-faint text-sm">Загрузка тарифов…</div>

      <div v-else class="grid grid-cols-1 md:grid-cols-3 gap-5 mb-8 text-left">
        <div
          v-for="plan in plans"
          :key="plan.slug"
          class="flex flex-col p-7 bg-panel rounded-xl relative"
          :class="plan.slug === 'pro' ? 'border-2 border-brand' : 'border border-rim'"
        >
          <div
            v-if="plan.slug === 'pro'"
            class="absolute -top-3 left-1/2 -translate-x-1/2 px-3 py-1 bg-brand text-white text-xs font-semibold rounded-full"
          >
            Популярный
          </div>

          <p
            class="text-xs font-semibold uppercase tracking-wider mb-3"
            :class="plan.slug === 'pro' ? 'text-brand' : 'text-ink-faint'"
          >
            {{ planLabels[plan.slug] ?? plan.name }}
          </p>
          <h2 class="text-xl font-bold text-ink mb-2">{{ planTitles[plan.slug] ?? plan.name }}</h2>
          <div class="mb-5">
            <span class="text-3xl font-bold text-ink">{{ formatPrice(plan.price) }}</span>
            <span v-if="plan.price > 0" class="text-sm text-ink-faint"> / мес</span>
          </div>

          <ul class="flex-1 space-y-2.5 mb-6">
            <li
              v-for="f in planFeatures[plan.slug] ?? plan.features"
              :key="f"
              class="flex items-start gap-2 text-sm text-ink-muted"
            >
              <span class="text-ok font-bold flex-shrink-0 mt-0.5">✓</span> {{ f }}
            </li>
          </ul>

          <p v-if="isCurrent(plan) && billing?.expires_at" class="text-xs text-ink-faint mb-3">
            Действует до {{ formatDate(billing.expires_at) }}
          </p>

          <button
            v-if="isCurrent(plan) && plan.price === 0"
            disabled
            class="w-full py-2.5 rounded-lg border border-rim bg-raised text-ink-muted text-sm font-medium cursor-default"
          >
            Текущий план
          </button>
          <button
            v-else-if="plan.price > 0"
            :disabled="paying !== null"
            class="w-full py-2.5 rounded-lg bg-brand text-white text-sm font-semibold hover:opacity-90 transition-opacity disabled:opacity-60 disabled:cursor-wait"
            @click="buy(plan)"
          >
            {{ paying === plan.slug ? 'Переходим к оплате…' : buyLabel(plan) }}
          </button>
          <button
            v-else
            disabled
            class="w-full py-2.5 rounded-lg border border-rim bg-raised text-ink-muted text-sm font-medium cursor-default"
          >
            Бесплатный
          </button>
        </div>
      </div>

      <p v-if="!loading" class="text-xs text-ink-faint max-w-[560px] mx-auto">
        Оформляя подписку, вы соглашаетесь на ежемесячные автоматические списания
        с привязанной карты до момента отмены. Отменить автопродление можно в любой
        момент в настройках — доступ сохранится до конца оплаченного периода.
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { formatPrice, usePayment, type PlanInfo } from '~/composables/usePayment'

useHead({ title: 'Тарифы' })

const { fetchPlans, checkout } = usePayment()
const { billing, refresh } = useBilling()

const plans = ref<PlanInfo[]>([])
const loading = ref(true)
const paying = ref<string | null>(null)

// Маркетинговые описания — локально (в БД фичи-заглушки на английском).
const planLabels: Record<string, string> = {
  free: 'Бесплатно',
  pro: 'Профессиональный',
  enterprise: 'Для команд',
}
const planTitles: Record<string, string> = {
  free: 'Базовый',
  pro: 'Профессиональный',
  enterprise: 'Корпоративный',
}
const planFeatures: Record<string, string[]> = {
  free: ['10 запросов в месяц', 'Базовая модель LLM', 'Поиск по загруженным документам'],
  pro: ['500 запросов в месяц', 'Продвинутая модель LLM', 'Приоритетная обработка', 'История диалогов', 'Экспорт ответов'],
  enterprise: ['Все из «Профессионального»', '5000 запросов в месяц', 'Интеграция с внутренними системами', 'SLA и техподдержка', 'Обучение на ваших документах'],
}

const planOrder = ['free', 'pro', 'enterprise']

function isCurrent(plan: PlanInfo): boolean {
  return billing.value?.plan_slug === plan.slug
}

function buyLabel(plan: PlanInfo): string {
  if (isCurrent(plan)) return `Продлить — ${formatPrice(plan.price)}`
  return `Оформить — ${formatPrice(plan.price)}/мес`
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString('ru-RU')
}

async function buy(plan: PlanInfo) {
  paying.value = plan.slug
  try {
    const resp = await checkout(plan.slug)
    window.location.href = resp.confirmation_url
  } catch {
    useToast().show('Не удалось создать платёж. Попробуйте позже.', 'error', 6000)
    paying.value = null
  }
}

onMounted(async () => {
  try {
    const [fetched] = await Promise.all([fetchPlans(), refresh()])
    plans.value = fetched.sort(
      (a, b) => planOrder.indexOf(a.slug) - planOrder.indexOf(b.slug),
    )
  } catch {
    useToast().show('Не удалось загрузить тарифы', 'error', 6000)
  } finally {
    loading.value = false
  }
})
</script>
