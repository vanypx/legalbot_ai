<template>
  <div class="h-full overflow-y-auto bg-canvas px-4 py-8 sm:px-6 sm:py-12">
    <div class="max-w-[680px] mx-auto text-center">
      <h1 class="text-3xl font-bold text-ink mb-2">Обновление тарифа</h1>
      <p class="text-[16px] text-ink-muted mb-10">
        Больше запросов, приоритетная обработка и расширенные возможности
      </p>

      <!-- Запланированный даунгрейд -->
      <div
        v-if="billing?.pending_plan_name && billing?.expires_at"
        class="mb-8 px-5 py-4 bg-panel border border-warning/40 rounded-xl flex items-center justify-between gap-4 text-left"
      >
        <p class="text-sm text-ink-muted">
          С {{ formatDate(billing.expires_at) }} тариф изменится на
          <span class="font-semibold text-ink">{{ billing.pending_plan_name }}</span>
        </p>
        <button
          class="px-3.5 py-2 rounded-lg border border-rim text-sm text-ink hover:bg-dimmed transition-colors cursor-pointer flex-shrink-0 disabled:opacity-60"
          :disabled="cancelingChange"
          @click="cancelChange"
        >
          Отменить
        </button>
      </div>

      <Transition name="fade" mode="out-in">
      <div v-if="loading" key="skel" class="grid grid-cols-1 md:grid-cols-2 gap-5 mb-8 text-left">
        <div
          v-for="i in 2"
          :key="i"
          class="flex flex-col p-7 bg-panel border border-rim rounded-xl gap-4"
        >
          <div class="skeleton h-3 w-24"></div>
          <div class="skeleton h-6 w-40"></div>
          <div class="skeleton h-8 w-28"></div>
          <div class="flex flex-col gap-2.5 mt-2">
            <div class="skeleton h-3.5 w-full"></div>
            <div class="skeleton h-3.5 w-5/6"></div>
            <div class="skeleton h-3.5 w-4/6"></div>
            <div class="skeleton h-3.5 w-3/6"></div>
          </div>
          <div class="skeleton h-10 w-full rounded-lg mt-3"></div>
        </div>
      </div>

      <div v-else key="plans" class="grid grid-cols-1 md:grid-cols-2 gap-5 mb-8 text-left">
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
            <template v-if="isComingSoon(plan)">
              <span class="text-2xl font-bold text-ink">По запросу</span>
            </template>
            <template v-else>
              <span class="text-3xl font-bold text-ink">{{ formatPrice(plan.price) }}</span>
              <span class="text-sm text-ink-faint"> / мес</span>
            </template>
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

          <!-- Тариф в разработке — неактивная кнопка, оформить нельзя -->
          <button
            v-if="isComingSoon(plan)"
            disabled
            class="w-full py-2.5 rounded-lg text-sm font-semibold border border-rim bg-raised text-ink-faint cursor-not-allowed"
            title="Тариф скоро будет доступен"
          >
            По запросу
          </button>
          <button
            v-else
            :disabled="paying !== null"
            class="w-full py-2.5 rounded-lg text-sm font-semibold transition-opacity disabled:opacity-60 disabled:cursor-wait"
            :class="isDowngrade(plan)
              ? 'border border-rim bg-raised text-ink hover:bg-dimmed'
              : 'bg-brand text-white hover:opacity-90'"
            @click="buy(plan)"
          >
            {{ paying === plan.slug ? 'Секунду…' : buyLabel(plan) }}
          </button>
        </div>
      </div>
      </Transition>

      <p v-if="!loading" class="text-xs text-ink-faint max-w-[560px] mx-auto">
        Оформляя подписку, вы принимаете условия
        <NuxtLink to="/legal/offer" target="_blank" class="text-brand hover:underline">Договора-оферты</NuxtLink>
        и соглашаетесь на ежемесячные автоматические списания с привязанной карты
        до момента отмены. Отменить автопродление можно в любой момент в настройках —
        доступ сохранится до конца оплаченного периода. Возврат денежных средств за
        неиспользованную часть периода — по запросу на support@legalbot-ai.ru
        (см. раздел 5 Оферты).
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { formatPrice, usePayment, type PlanInfo } from '~/composables/usePayment'

useHead({ title: 'Тарифы' })

const { fetchPlans, checkout, cancelPlanChange } = usePayment()
const { billing, refresh } = useBilling()

const plans = ref<PlanInfo[]>([])
const loading = ref(true)
const paying = ref<string | null>(null)
const cancelingChange = ref(false)

// Маркетинговые описания — локально (в БД фичи-заглушки на английском).
const planLabels: Record<string, string> = {
  pro: 'Для специалистов',
  enterprise: 'Для команд',
}
const planTitles: Record<string, string> = {
  pro: 'Профессиональный',
  enterprise: 'Корпоративный',
}
const planFeatures: Record<string, string[]> = {
  pro: ['100 запросов в месяц', 'Продвинутая модель LLM', 'Приоритетная обработка', 'История диалогов', 'Экспорт ответов'],
  enterprise: ['Все из «Профессионального»', '1000 запросов в месяц', 'Интеграция с внутренними системами', 'SLA и техподдержка', 'Обучение на ваших документах'],
}

const planOrder = ['pro', 'enterprise']

function isCurrent(plan: PlanInfo): boolean {
  return billing.value?.plan_slug === plan.slug
}

// Тарифы в разработке — оформить пока нельзя, кнопка неактивна.
const comingSoonSlugs = ['enterprise']
function isComingSoon(plan: PlanInfo): boolean {
  return comingSoonSlugs.includes(plan.slug)
}

// Дешевле текущего активного платного тарифа → даунгрейд (вступит в силу позже).
function isDowngrade(plan: PlanInfo): boolean {
  const b = billing.value
  return !!b && b.plan_price > plan.price && !!b.expires_at
}

function buyLabel(plan: PlanInfo): string {
  if (isCurrent(plan)) return `Продлить — ${formatPrice(plan.price)}`
  if (isDowngrade(plan)) return `Перейти с ${billing.value?.expires_at ? formatDate(billing.value.expires_at) : 'нового периода'}`
  return `Оформить — ${formatPrice(plan.price)}/мес`
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString('ru-RU')
}

async function buy(plan: PlanInfo) {
  paying.value = plan.slug
  try {
    const resp = await checkout(plan.slug)
    if (resp.scheduled) {
      await refresh()
      useToast().show(
        `Переход на «${planTitles[plan.slug] ?? plan.name}» запланирован${resp.effective_at ? ` на ${formatDate(resp.effective_at)}` : ''}`,
        'success', 6000,
      )
      paying.value = null
      return
    }
    if (resp.confirmation_url) {
      window.location.href = resp.confirmation_url
      return
    }
    throw new Error('empty checkout response')
  } catch (e: any) {
    // 503 — реальный платёжный провайдер ещё не настроен на сервере.
    const status = e?.status ?? e?.statusCode
    useToast().show(
      status === 503
        ? 'Оплата временно недоступна. Попробуйте позже.'
        : 'Не удалось создать платёж. Попробуйте позже.',
      'error', 6000,
    )
    paying.value = null
  }
}

async function cancelChange() {
  cancelingChange.value = true
  try {
    await cancelPlanChange()
    await refresh()
    useToast().show('Смена тарифа отменена', 'success', 4000)
  } catch {
    useToast().show('Не удалось отменить смену тарифа', 'error', 5000)
  } finally {
    cancelingChange.value = false
  }
}

onMounted(async () => {
  try {
    const [fetched] = await Promise.all([fetchPlans(), refresh()])
    plans.value = fetched
      .filter((p) => p.price > 0)
      .sort((a, b) => planOrder.indexOf(a.slug) - planOrder.indexOf(b.slug))
  } catch {
    useToast().show('Не удалось загрузить тарифы', 'error', 6000)
  } finally {
    loading.value = false
  }
})
</script>
