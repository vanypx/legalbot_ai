<template>
  <div class="h-full overflow-y-auto bg-canvas px-4 py-6 sm:px-6 sm:py-8">
    <div class="max-w-[620px] mx-auto">
      <h1 class="text-2xl font-bold text-ink mb-8 font-display tracking-tight">Настройки</h1>

      <!-- Appearance -->
      <section class="mb-8">
        <h2 class="text-xs font-semibold uppercase tracking-wider text-ink-faint pb-2 mb-4 border-b border-rim">
          Внешний вид
        </h2>
        <div class="flex items-center justify-between gap-x-4 gap-y-2 py-3 flex-wrap">
          <div>
            <p class="text-[15px] font-medium text-ink">Тема</p>
            <p class="text-sm text-ink-muted">Переключение между темной и светлой темой</p>
          </div>
          <div class="flex border border-rim rounded-lg overflow-hidden">
            <button
              class="flex items-center gap-1.5 px-3.5 py-2 text-sm transition-colors cursor-pointer"
              :class="theme === 'dark' ? 'bg-brand-dim text-ink font-semibold' : 'bg-panel text-ink-muted hover:bg-dimmed'"
              @click="theme !== 'dark' && toggle()"
            >
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>
              </svg>
              Темная
            </button>
            <button
              class="flex items-center gap-1.5 px-3.5 py-2 text-sm border-l border-rim transition-colors cursor-pointer"
              :class="theme === 'light' ? 'bg-brand-dim text-ink font-semibold' : 'bg-panel text-ink-muted hover:bg-dimmed'"
              @click="theme !== 'light' && toggle()"
            >
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="5"/>
                <line x1="12" y1="1" x2="12" y2="3"/><line x1="12" y1="21" x2="12" y2="23"/>
                <line x1="4.22" y1="4.22" x2="5.64" y2="5.64"/><line x1="18.36" y1="18.36" x2="19.78" y2="19.78"/>
                <line x1="1" y1="12" x2="3" y2="12"/><line x1="21" y1="12" x2="23" y2="12"/>
                <line x1="4.22" y1="19.78" x2="5.64" y2="18.36"/><line x1="18.36" y1="5.64" x2="19.78" y2="4.22"/>
              </svg>
              Светлая
            </button>
          </div>
        </div>

        <!-- Palette picker — компактная строка круглых свотчей,
             в одном ритме со строкой «Тема» (label слева, контрол справа). -->
        <div class="flex items-center justify-between gap-4 py-3">
          <div class="min-w-0">
            <p class="text-[15px] font-medium text-ink">Акцентный цвет</p>
            <p class="text-sm text-ink-muted truncate">{{ activePaletteLabel }}</p>
          </div>
          <div class="flex items-center gap-2 flex-shrink-0" role="radiogroup" aria-label="Акцентный цвет">
            <button
              v-for="p in palettes" :key="p.id"
              class="palette-dot relative w-7 h-7 rounded-full cursor-pointer"
              :class="palette === p.id ? 'palette-dot-active' : ''"
              :style="{ background: p.preview }"
              :title="p.label"
              role="radio"
              :aria-checked="palette === p.id"
              :aria-label="p.label"
              @click="onSelectPalette(p.id)"
            >
              <svg
                v-if="palette === p.id"
                class="palette-dot-check absolute inset-0 m-auto"
                width="13" height="13" viewBox="0 0 24 24" fill="none"
                stroke="white" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"
              >
                <polyline points="20 6 9 17 4 12"/>
              </svg>
            </button>
          </div>
        </div>
      </section>

      <!-- Subscription -->
      <section v-if="isLoggedIn" class="mb-8">
        <h2 class="text-xs font-semibold uppercase tracking-wider text-ink-faint pb-2 mb-4 border-b border-rim">
          Подписка и лимиты
        </h2>
        <Transition name="fade" mode="out-in">
        <div v-if="billing" key="content" class="py-3 flex flex-col gap-3">
          <div class="flex items-center justify-between gap-4">
            <div>
              <p class="text-[15px] font-medium text-ink">Текущий тариф</p>
              <p class="text-sm text-ink-muted">{{ billing.plan_name }}</p>
            </div>
            <NuxtLink
              to="/subscription"
              class="px-4 py-2 rounded-lg border border-rim text-sm text-ink hover:bg-dimmed transition-colors"
            >
              Изменить тариф
            </NuxtLink>
          </div>
          <div class="flex flex-col gap-1.5">
            <div class="flex justify-between text-sm">
              <span class="text-ink-muted">Запросы в месяц</span>
              <span class="text-ink font-medium">
                Осталось: {{ Math.max(0, billing.limit_requests - billing.used_requests) }}/{{ billing.limit_requests }}
              </span>
            </div>
            <div class="h-1.5 bg-rim rounded-full overflow-hidden">
              <div
                class="h-full rounded-full transition-[width] duration-300"
                :class="usagePercent >= 90 ? 'bg-danger' : usagePercent >= 70 ? 'bg-warning' : 'bg-brand'"
                :style="{ width: usagePercent + '%' }"
              />
            </div>
          </div>

          <!-- Запланированная смена тарифа -->
          <div v-if="billing.pending_plan_name && billing.expires_at" class="flex items-center justify-between gap-4 pt-1">
            <div>
              <p class="text-[15px] font-medium text-ink">Смена тарифа</p>
              <p class="text-sm text-ink-muted">
                С {{ formatDate(billing.expires_at) }} — «{{ billing.pending_plan_name }}»
              </p>
            </div>
            <button
              class="px-4 py-2 rounded-lg border border-rim text-sm text-ink hover:bg-dimmed transition-colors cursor-pointer disabled:opacity-60"
              :disabled="planChangeLoading"
              @click="onCancelPlanChange"
            >
              Отменить
            </button>
          </div>

          <!-- Автопродление (только для платных тарифов) -->
          <div v-if="billing.plan_price > 0" class="flex items-center justify-between gap-4 pt-1">
            <div>
              <p class="text-[15px] font-medium text-ink">Автопродление</p>
              <p class="text-sm text-ink-muted">
                <template v-if="billing.auto_renew && billing.expires_at">
                  Спишется {{ formatPrice(billing.plan_price) }} {{ formatDate(billing.expires_at) }}
                  <template v-if="billing.card_summary"> с карты {{ billing.card_summary }}</template>
                </template>
                <template v-else-if="billing.expires_at">
                  Подписка закончится {{ formatDate(billing.expires_at) }}
                </template>
                <template v-else>Автосписания отключены</template>
              </p>
            </div>
            <button
              class="px-4 py-2 rounded-lg border text-sm transition-colors cursor-pointer disabled:opacity-60"
              :class="billing.auto_renew
                ? 'border-danger text-danger hover:bg-danger/10'
                : 'border-rim text-ink hover:bg-dimmed'"
              :disabled="autoRenewLoading"
              @click="toggleAutoRenew"
            >
              {{ billing.auto_renew ? 'Отключить' : 'Включить' }}
            </button>
          </div>
        </div>
        <div v-else key="skel" class="py-3 flex flex-col gap-3">
          <div class="flex items-center justify-between gap-4">
            <div class="flex flex-col gap-2">
              <div class="skeleton h-[18px] w-32"></div>
              <div class="skeleton h-3.5 w-24"></div>
            </div>
            <div class="skeleton h-9 w-32 rounded-lg flex-shrink-0"></div>
          </div>
          <div class="flex flex-col gap-2 pt-1">
            <div class="skeleton h-3.5 w-full"></div>
            <div class="skeleton h-1.5 w-full rounded-full"></div>
          </div>
        </div>
        </Transition>
      </section>

      <!-- Payment history — плавное появление после async-загрузки (не «моргает») -->
      <Transition name="fade-up">
      <section v-if="isLoggedIn && payments.length" class="mb-8">
        <h2 class="text-xs font-semibold uppercase tracking-wider text-ink-faint pb-2 mb-4 border-b border-rim">
          История платежей
        </h2>
        <div class="flex flex-col divide-y divide-rim">
          <div v-for="p in payments" :key="p.id" class="flex items-center justify-between gap-4 py-3">
            <div>
              <p class="text-[15px] font-medium text-ink">
                {{ p.plan_name || p.plan_slug }}
                <span v-if="p.purpose === 'renewal'" class="text-xs text-ink-faint font-normal">· автопродление</span>
              </p>
              <p class="text-sm text-ink-muted">{{ formatDateTime(p.created_at) }}</p>
            </div>
            <div class="flex items-center gap-3">
              <span class="text-sm font-medium text-ink">{{ formatPrice(p.amount) }}</span>
              <span
                class="px-2 py-0.5 rounded-full text-xs font-medium"
                :class="{
                  'bg-ok/10 text-ok': p.status === 'paid',
                  'bg-warning/10 text-warning': p.status === 'pending',
                  'bg-danger/10 text-danger': p.status === 'canceled',
                }"
              >
                {{ paymentStatusLabel(p.status) }}
              </span>
            </div>
          </div>
        </div>
      </section>
      </Transition>

      <!-- Account -->
      <section class="mb-8">
        <h2 class="text-xs font-semibold uppercase tracking-wider text-ink-faint pb-2 mb-4 border-b border-rim">
          Аккаунт
        </h2>
        <template v-if="isLoggedIn">
          <div class="flex items-center justify-between gap-4 py-3">
            <div class="min-w-0 flex-1">
              <p class="text-[15px] font-medium text-ink">Email</p>
              <p class="text-sm text-ink-muted break-all">{{ user?.email }}</p>
            </div>
          </div>

          <!-- Change password -->
          <div class="py-3">
            <div class="flex items-center justify-between gap-4">
              <div>
                <p class="text-[15px] font-medium text-ink">Пароль</p>
                <p class="text-sm text-ink-muted">Изменить пароль от аккаунта</p>
              </div>
              <button
                v-if="!showPasswordForm"
                class="px-4 py-2 rounded-lg border border-rim text-sm text-ink hover:bg-dimmed transition-colors cursor-pointer"
                @click="showPasswordForm = true"
              >
                Сменить пароль
              </button>
              <button
                v-else
                class="px-4 py-2 rounded-lg border border-rim text-sm text-ink-muted hover:bg-dimmed transition-colors cursor-pointer"
                @click="cancelPasswordChange"
              >
                Отмена
              </button>
            </div>
            <Transition name="form-reveal">
            <form v-if="showPasswordForm" class="flex flex-col gap-3 max-w-[360px] mt-4" @submit.prevent="handleChangePassword">
              <div class="relative">
                <input
                  v-model="currentPassword"
                  :type="showCurrent ? 'text' : 'password'"
                  placeholder="Текущий пароль"
                  required
                  autocomplete="current-password"
                  class="settings-input pr-10"
                />
                <button type="button" class="eye-btn" @click="showCurrent = !showCurrent">
                  <svg v-if="showCurrent" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
                  <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94"/><path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19"/><line x1="1" y1="1" x2="23" y2="23"/></svg>
                </button>
              </div>
              <div>
                <div class="relative">
                  <input
                    v-model="newPassword"
                    :type="showNew ? 'text' : 'password'"
                    placeholder="Новый пароль"
                    required
                    autocomplete="new-password"
                    class="settings-input pr-10"
                  />
                  <button type="button" class="eye-btn" @click="showNew = !showNew">
                    <svg v-if="showNew" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
                    <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94"/><path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19"/><line x1="1" y1="1" x2="23" y2="23"/></svg>
                  </button>
                </div>
                <div v-if="newPassword" class="mt-2 flex items-center gap-2">
                  <div class="flex-1 h-1 rounded-full bg-rim overflow-hidden">
                    <div class="h-full rounded-full transition-[width] duration-300" :class="strengthBarClass" :style="{ width: strengthPercent + '%' }" />
                  </div>
                  <span class="text-xs whitespace-nowrap" :class="strengthTextClass">{{ strengthLabel }}</span>
                </div>
              </div>
              <div class="relative">
                <input
                  v-model="confirmPassword"
                  :type="showConfirmPw ? 'text' : 'password'"
                  placeholder="Подтвердите новый пароль"
                  required
                  autocomplete="new-password"
                  class="settings-input pr-10"
                />
                <button type="button" class="eye-btn" @click="showConfirmPw = !showConfirmPw">
                  <svg v-if="showConfirmPw" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
                  <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94"/><path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19"/><line x1="1" y1="1" x2="23" y2="23"/></svg>
                </button>
              </div>
              <Transition name="error-slide">
                <p v-if="pwError" class="text-sm text-danger">{{ pwError }}</p>
              </Transition>
              <Transition name="error-slide">
                <p v-if="pwSuccess" class="text-sm text-ok">{{ pwSuccess }}</p>
              </Transition>
              <button
                type="submit"
                class="self-start px-4 py-2 rounded-lg bg-brand text-white text-sm font-medium hover:bg-brand-lit transition-colors cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed"
                :disabled="pwLoading"
              >
                {{ pwLoading ? 'Сохранение...' : 'Сохранить' }}
              </button>
            </form>
            </Transition>
          </div>

          <div class="flex items-center justify-between gap-4 py-3">
            <div>
              <p class="text-[15px] font-medium text-ink">Выйти из аккаунта</p>
              <p class="text-sm text-ink-muted">Вы будете перенаправлены на главную страницу</p>
            </div>
            <button
              class="px-4 py-2 rounded-lg border border-danger text-danger text-sm hover:bg-danger/10 transition-colors cursor-pointer"
              @click="handleLogout"
            >
              Выйти
            </button>
          </div>
        </template>
        <template v-else>
          <div class="flex items-center justify-between gap-4 py-3">
            <div>
              <p class="text-[15px] font-medium text-ink">Вы не авторизованы</p>
              <p class="text-sm text-ink-muted">Войдите, чтобы сохранять историю диалогов</p>
            </div>
            <NuxtLink
              to="/auth/login"
              class="px-4 py-2 rounded-lg bg-brand text-white text-sm font-medium hover:bg-brand-lit transition-colors"
            >
              Войти
            </NuxtLink>
          </div>
        </template>
      </section>

      <!-- Legal documents -->
      <section class="mb-8">
        <h2 class="text-xs font-semibold uppercase tracking-wider text-ink-faint pb-2 mb-4 border-b border-rim">
          Документы
        </h2>
        <div class="flex flex-col divide-y divide-rim">
          <NuxtLink
            v-for="d in legalDocs"
            :key="d.to"
            :to="d.to"
            class="flex items-center justify-between gap-4 py-3 group"
          >
            <span class="text-[15px] text-ink group-hover:text-brand transition-colors">{{ d.title }}</span>
            <svg class="flex-shrink-0 text-ink-faint group-hover:text-brand transition-colors" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
              <polyline points="9 18 15 12 9 6" />
            </svg>
          </NuxtLink>
        </div>
      </section>

      <!-- About -->
      <section>
        <h2 class="text-xs font-semibold uppercase tracking-wider text-ink-faint pb-2 mb-4 border-b border-rim">
          О приложении
        </h2>
        <div class="py-3">
          <p class="text-[15px] font-medium text-ink">LegalBot AI</p>
          <p class="text-sm text-ink-muted">Юридический AI-ассистент для российского рынка. Версия MVP.</p>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { formatPrice, usePayment, type PaymentItem } from '~/composables/usePayment'

useHead({ title: 'Настройки' })

const legalDocs = [
  { to: '/legal/offer', title: 'Договор-оферта' },
  { to: '/legal/privacy', title: 'Политика конфиденциальности' },
  { to: '/legal/consent', title: 'Согласие на обработку персональных данных' },
]

const { theme, toggle } = useTheme()
const { palette, palettes, set: setPalette } = usePalette()
const { user, isLoggedIn, logout, changePassword } = useAuth()
const { billing, usagePercent, refresh: refreshBilling } = useBilling()
const { fetchPayments, setAutoRenew, cancelPlanChange } = usePayment()

const payments = ref<PaymentItem[]>([])
const autoRenewLoading = ref(false)
const planChangeLoading = ref(false)

async function onCancelPlanChange() {
  planChangeLoading.value = true
  try {
    await cancelPlanChange()
    await refreshBilling()
    useToast().show('Смена тарифа отменена', 'success', 4000)
  } catch {
    useToast().show('Не удалось отменить смену тарифа', 'error', 5000)
  } finally {
    planChangeLoading.value = false
  }
}

onMounted(() => {
  if (isLoggedIn.value) {
    refreshBilling()
    fetchPayments().then((items) => { payments.value = items }).catch(() => {})
  }
})

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString('ru-RU')
}

function formatDateTime(iso: string): string {
  return new Date(iso).toLocaleString('ru-RU', { dateStyle: 'short', timeStyle: 'short' })
}

function paymentStatusLabel(status: string): string {
  return { paid: 'Оплачен', pending: 'Ожидает', canceled: 'Отменён' }[status] ?? status
}

async function toggleAutoRenew() {
  if (!billing.value) return
  autoRenewLoading.value = true
  try {
    await setAutoRenew(!billing.value.auto_renew)
    await refreshBilling()
    useToast().show(
      billing.value?.auto_renew ? 'Автопродление включено' : 'Автопродление отключено',
      'success', 4000,
    )
  } catch {
    useToast().show('Не удалось изменить автопродление', 'error', 5000)
  } finally {
    autoRenewLoading.value = false
  }
}

async function onSelectPalette(id: string) {
  if (palette.value === id) return
  await setPalette(id as any)
}

const activePaletteLabel = computed(() =>
  palettes.find(p => p.id === palette.value)?.label ?? 'Акцентный цвет интерфейса',
)

const showPasswordForm = ref(false)
const currentPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const showCurrent = ref(false)
const showNew = ref(false)
const showConfirmPw = ref(false)
const pwError = ref('')
const pwSuccess = ref('')
const pwLoading = ref(false)

function cancelPasswordChange() {
  showPasswordForm.value = false
  currentPassword.value = ''
  newPassword.value = ''
  confirmPassword.value = ''
  showCurrent.value = false
  showNew.value = false
  showConfirmPw.value = false
  pwError.value = ''
  pwSuccess.value = ''
}

function getPasswordStrength(pw: string): number {
  if (!pw) return 0
  if (pw.length < 6) return 1
  let score = 0
  if (pw.length >= 8) score++
  if (pw.length >= 10) score++
  if (/[a-z]/.test(pw) && /[A-Z]/.test(pw)) score++
  if (/\d/.test(pw)) score++
  if (/[^a-zA-Z0-9]/.test(pw)) score++
  if (score <= 1) return 2
  if (score <= 3) return 3
  return 4
}

const strength = computed(() => getPasswordStrength(newPassword.value))
const strengthLabel = computed(() => ['', 'Ненадежный', 'Слабый', 'Средний', 'Надежный'][strength.value])
const strengthBarClass = computed(() => ['', 'bg-danger', 'bg-danger', 'bg-warning', 'bg-ok'][strength.value])
const strengthTextClass = computed(() => ['', 'text-danger', 'text-danger', 'text-warning', 'text-ok'][strength.value])
const strengthPercent = computed(() => [0, 25, 50, 75, 100][strength.value])

async function handleChangePassword() {
  pwError.value = ''
  pwSuccess.value = ''
  if (newPassword.value.length < 6) {
    pwError.value = 'Пароль должен быть не менее 6 символов'
    return
  }
  if (newPassword.value !== confirmPassword.value) {
    pwError.value = 'Пароли не совпадают'
    return
  }
  pwLoading.value = true
  try {
    await changePassword(currentPassword.value, newPassword.value)
    pwSuccess.value = 'Пароль успешно изменен'
    currentPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
  } catch (e: any) {
    pwError.value = e?.data || e?.message || 'Ошибка смены пароля'
  } finally {
    pwLoading.value = false
  }
}

async function handleLogout() {
  await logout()
}
</script>

<style scoped>
.settings-input {
  padding: 8px 12px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--bg-input);
  color: var(--text-primary);
  font-size: 14px;
  outline: none;
  transition: border-color 0.15s;
  width: 100%;
}
.settings-input:focus { border-color: var(--accent); }
.settings-input::placeholder { color: var(--text-tertiary); }
.eye-btn {
  position: absolute;
  right: 10px;
  top: 50%;
  transform: translateY(-50%);
  color: var(--text-tertiary);
  cursor: pointer;
  transition: color 0.15s;
}
.eye-btn:hover { color: var(--text-primary); }

/* ─── Круглые свотчи акцентного цвета ─── */
.palette-dot {
  border: none;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.15);
  transition: transform 140ms var(--ease-spring), box-shadow 140ms ease;
}
.palette-dot:hover { transform: scale(1.12); }
.palette-dot-active {
  /* Кольцо цветом самого свотча с зазором под фон страницы */
  box-shadow:
    0 0 0 2px var(--bg-canvas),
    0 0 0 4px currentColor,
    inset 0 0 0 1px rgba(0, 0, 0, 0.15);
  color: var(--accent);
}
.palette-dot-check {
  animation: palette-check-pop 200ms cubic-bezier(0.34, 1.56, 0.64, 1);
  filter: drop-shadow(0 1px 1px rgba(0, 0, 0, 0.35));
}
@keyframes palette-check-pop {
  0%   { transform: scale(0.3); opacity: 0; }
  100% { transform: scale(1); opacity: 1; }
}
.palette-dot:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

/* ─── Password form reveal — opacity + slide вместо max-height
   (форма имеет динамическую высоту из-за strength-bar). ─── */
.form-reveal-enter-active {
  transition: opacity 240ms var(--ease-out), transform 240ms var(--ease-out);
}
.form-reveal-leave-active {
  transition: opacity 180ms var(--ease-out), transform 180ms var(--ease-out);
}
.form-reveal-enter-from {
  opacity: 0;
  transform: translateY(-6px);
}
.form-reveal-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

/* ─── Inline error/success messages slide ─── */
.error-slide-enter-active {
  transition: opacity 180ms var(--ease-out), transform 180ms var(--ease-out);
}
.error-slide-leave-active {
  transition: opacity 140ms var(--ease-out);
}
.error-slide-enter-from {
  opacity: 0;
  transform: translateY(-4px);
}
.error-slide-leave-to {
  opacity: 0;
}
</style>
