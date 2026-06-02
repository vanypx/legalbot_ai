<template>
  <div
    class="risk-card relative rounded-lg border border-rim bg-panel overflow-hidden"
    :class="{ 'risk-card-clickable': hasFragment }"
    :title="hasFragment ? 'Перейти к фрагменту в тексте' : ''"
    @click="onCardClick"
  >
    <!-- Left color bar -->
    <div
      class="absolute top-2 bottom-2 w-[3px] rounded-full"
      :style="{ background: barColor, left: '6px' }"
    />

    <!-- Header -->
    <div class="flex items-center gap-2.5 px-4 pt-3 pl-[18px]">
      <span
        class="flex-shrink-0 text-[11px] font-bold uppercase px-2 py-0.5 rounded-md tracking-wide"
        :class="badgeClass"
      >
        {{ riskLabel }}
      </span>
      <span
        class="text-[13px] text-ink-muted flex-1 truncate font-medium"
        :title="risk.law_reference"
      >
        {{ risk.law_reference }}
      </span>
      <!-- Быстрая оценка риска (палец) + сообщить о неточности (флажок). -->
      <div class="flex items-center gap-0.5 flex-shrink-0">
        <!-- Палец вверх: риск корректный -->
        <button
          class="fb-thumb flex items-center justify-center w-6 h-6 rounded transition-colors active:scale-90"
          :class="thumbClass('up')"
          :title="canFeedback ? 'Риск корректный' : 'Оценить можно после сохранения анализа'"
          @click.stop="onThumb('up')"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" :fill="rating === 'up' ? 'currentColor' : 'none'"
               stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M7 10v12"/>
            <path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z"/>
          </svg>
        </button>
        <!-- Палец вниз: риск лишний или неверный -->
        <button
          class="fb-thumb flex items-center justify-center w-6 h-6 rounded transition-colors active:scale-90"
          :class="thumbClass('down')"
          :title="canFeedback ? 'Риск лишний или неверный' : 'Оценить можно после сохранения анализа'"
          @click.stop="onThumb('down')"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" :fill="rating === 'down' ? 'currentColor' : 'none'"
               stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M17 14V2"/>
            <path d="M9 18.12 10 14H4.17a2 2 0 0 1-1.92-2.56l2.33-8A2 2 0 0 1 6.5 2H20a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2.76a2 2 0 0 0-1.79 1.11L12 22a3.13 3.13 0 0 1-3-3.88Z"/>
          </svg>
        </button>
        <!-- Тихий флажок: сообщить о неточности (детальный фидбэк) -->
        <button
          class="fb-flag flex items-center justify-center w-6 h-6 rounded transition-colors"
          :class="flagClass"
          :title="flagTitle"
          @click.stop="onFlagClick"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" :fill="flagActive ? 'currentColor' : 'none'"
               stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M4 15s1-1 4-1 5 2 8 2 4-1 4-1V3s-1 1-4 1-5-2-8-2-4 1-4 1z"/>
            <line x1="4" y1="22" x2="4" y2="15"/>
          </svg>
        </button>
      </div>
    </div>

    <!-- Body -->
    <div class="px-4 pl-[18px] pb-4 pt-2 flex flex-col gap-2.5">
      <!-- Fragment quote -->
      <blockquote
        v-if="hasFragment"
        class="border-l-2 border-rim-strong pl-3 text-[13px] leading-[1.55] text-ink-muted italic"
      >
        &laquo;{{ risk.fragment }}&raquo;
      </blockquote>

      <!-- Description -->
      <p class="text-[13.5px] leading-[1.6] text-ink">{{ risk.description }}</p>

      <!-- Recommendation -->
      <div
        class="rounded-lg px-3 py-2.5 flex gap-2.5 items-start mt-1"
        :style="{ background: 'color-mix(in oklab, var(--accent) 7%, transparent)' }"
      >
        <svg
          width="16" height="16" viewBox="0 0 24 24" fill="currentColor"
          class="flex-shrink-0 mt-[2px]"
          :style="{ color: 'var(--accent)' }"
        >
          <path d="M13 2 3 14h7l-1 8 10-12h-7l1-8z"/>
        </svg>
        <p class="text-[13px] leading-[1.55]">
          <span class="font-semibold mr-1" :style="{ color: 'var(--accent)' }">Рекомендация:</span><span class="text-ink">{{ risk.suggestion }}</span>
        </p>
      </div>
    </div>

    <!-- Инлайн-форма фидбэка: разворачивается из шапки по клику на флажок. -->
    <Transition name="fb-expand">
      <div v-if="feedbackOpen" class="fb-panel" @click.stop>
        <div class="fb-panel-inner">
          <div class="px-4 pl-[18px] pb-4">
            <div class="border-t border-rim pt-3">
          <!-- Состояние «спасибо» -->
          <div v-if="submitted" class="flex items-center gap-2.5 py-1">
            <span class="fb-check flex-none w-5 h-5 rounded-full bg-brand flex items-center justify-center">
              <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="white" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round">
                <polyline points="20 6 9 17 4 12"/>
              </svg>
            </span>
            <span class="text-[13px] text-ink">Спасибо! Это поможет улучшить анализ.</span>
          </div>

          <!-- Форма -->
          <div v-else class="flex flex-col gap-2.5">
            <p class="text-[12px] font-medium text-ink-muted">Что не так с этим риском?</p>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="t in FEEDBACK_TAGS"
                :key="t.id"
                type="button"
                class="fb-chip text-[11px] px-2.5 py-1 rounded-full border transition-colors cursor-pointer"
                :class="selectedTag === t.id
                  ? 'bg-brand border-brand text-white'
                  : 'border-rim text-ink-muted hover:border-ink-faint hover:text-ink'"
                @click="toggleTag(t.id)"
              >
                {{ t.label }}
              </button>
            </div>
            <textarea
              v-model="comment"
              rows="2"
              placeholder="Опишите, почему вы считаете это ошибкой…"
              class="fb-textarea w-full bg-field border border-rim rounded-lg px-3 py-2 text-[13px] text-ink placeholder:text-ink-faint resize-y focus:outline-none focus:border-brand transition-colors"
            />
            <p v-if="submitError" class="text-[11px] text-danger">{{ submitError }}</p>
            <div class="flex items-center justify-end gap-1">
              <button
                type="button"
                class="text-[12px] text-ink-faint hover:text-ink px-2.5 py-1.5 rounded-lg transition-colors cursor-pointer"
                @click="closeFeedback"
              >
                Отмена
              </button>
              <button
                type="button"
                :disabled="!canSubmit || submitting"
                class="text-[12px] font-semibold px-3 py-1.5 rounded-lg transition-colors"
                :class="canSubmit && !submitting
                  ? 'bg-brand text-white hover:opacity-90 cursor-pointer'
                  : 'bg-raised text-ink-faint cursor-not-allowed'"
                @click="submit"
              >
                {{ submitting ? 'Отправка…' : 'Отправить' }}
              </button>
            </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import type { AdRisk } from '~/composables/useAnalyze'
import type { RiskFeedbackEntry } from '~/composables/useAnalysisHistory'

const props = defineProps<{
  risk: AdRisk
  idx?: number
  analysisId?: string
  initialFeedback?: RiskFeedbackEntry | null
}>()
const emit = defineEmits<{ 'jump-to-fragment': [idx: number] }>()

function onCardClick(e: MouseEvent) {
  // Игнорим клики по интерактивным элементам внутри карточки (флажок, форма и т.п.).
  const target = e.target as HTMLElement
  if (target.closest('button, a, .fb-panel')) return
  if (!hasFragment.value || props.idx === undefined) return
  emit('jump-to-fragment', props.idx)
}

// ─── Фидбэк по риску ───
const { submitFeedback } = useFeedback()

const FEEDBACK_TAGS = [
  { id: 'false_positive', label: 'ложное срабатывание' },
  { id: 'wrong_law', label: 'неверная статья' },
  { id: 'wrong_severity', label: 'неверный уровень' },
  { id: 'wording', label: 'формулировка' },
  { id: 'other', label: 'другое' },
] as const

const feedbackOpen = ref(false)
const selectedTag = ref<string | null>(null)
const comment = ref('')
const rating = ref<'up' | 'down' | null>(null)  // быстрый палец — отдельный сигнал
const submitting = ref(false)
const submitted = ref(false)
const submitError = ref<string | null>(null)

// Гидрация из ранее сохранённого фидбэка (приходит при загрузке анализа) — чтобы
// после перезагрузки палец/тег/коммент не пропадали и не затирались новым POST.
watch(() => props.initialFeedback, (fb) => {
  rating.value = fb?.rating === 'up' || fb?.rating === 'down' ? fb.rating : null
  selectedTag.value = fb?.label || null
  comment.value = fb?.comment || ''
}, { immediate: true })

// Фидбэк доступен только когда анализ сохранён (есть id) — иначе не к чему привязать.
const canFeedback = computed(() => !!props.analysisId)
const canSubmit = computed(() => !!comment.value.trim() || !!selectedTag.value)

// Есть детальный фидбэк (тег/коммент) — флажок остаётся подсвеченным как отметка.
const hasDetailedFeedback = computed(() => !!selectedTag.value || !!comment.value.trim())
// Флажок «активен» (подсвечен и залит): форма открыта, только что отправлено,
// либо детальный фидбэк уже оставлен ранее.
const flagActive = computed(() => feedbackOpen.value || submitted.value || hasDetailedFeedback.value)
const flagClass = computed(() => {
  if (!canFeedback.value) return 'text-ink-faint opacity-40 cursor-not-allowed'
  if (flagActive.value) return 'text-brand bg-brand-dim cursor-pointer'
  return 'text-ink-faint hover:text-ink hover:bg-dimmed cursor-pointer'
})
const flagTitle = computed(() => {
  if (!canFeedback.value) return 'Сообщить о неточности можно после сохранения анализа'
  if (submitted.value || hasDetailedFeedback.value) return 'Вы сообщили о неточности — можно изменить'
  return 'Сообщить о неточности'
})

function onFlagClick() {
  if (!canFeedback.value) return
  feedbackOpen.value = !feedbackOpen.value
}

function closeFeedback() {
  feedbackOpen.value = false
  submitError.value = null
}

function toggleTag(id: string) {
  selectedTag.value = selectedTag.value === id ? null : id
}

// Палец: активный — просто залит тем же цветом (без перекраски), иначе бледный контур.
function thumbClass(dir: 'up' | 'down') {
  if (!canFeedback.value) return 'text-ink-faint opacity-40 cursor-not-allowed'
  if (rating.value === dir) return 'text-ink cursor-pointer'
  return 'text-ink-faint hover:text-ink hover:bg-dimmed cursor-pointer'
}

// sendFeedback — шлёт ПОЛНОЕ текущее состояние (палец + тег + коммент) одним
// upsert'ом, чтобы палец и детальный фидбэк не затирали друг друга.
async function sendFeedback() {
  if (!props.analysisId || props.idx === undefined) return
  await submitFeedback(props.analysisId, props.idx, props.risk, {
    rating: rating.value ?? '',
    label: selectedTag.value ?? '',
    comment: comment.value.trim(),
  })
}

// Палец — независимый быстрый сигнал: оптимистично переключаем и сразу шлём;
// при ошибке откатываем.
async function onThumb(dir: 'up' | 'down') {
  if (!canFeedback.value) return
  const prev = rating.value
  rating.value = rating.value === dir ? null : dir
  try {
    await sendFeedback()
  } catch {
    rating.value = prev
  }
}

async function submit() {
  if (!canSubmit.value || submitting.value) return
  if (!props.analysisId || props.idx === undefined) return
  submitting.value = true
  submitError.value = null
  try {
    await sendFeedback()
    submitted.value = true
    // Свернуть после короткой паузы; флажок остаётся подсвеченным как отметка ✓.
    setTimeout(() => { feedbackOpen.value = false }, 1700)
  } catch {
    submitError.value = 'Не удалось отправить. Попробуйте ещё раз.'
  } finally {
    submitting.value = false
  }
}

const hasFragment = computed(() => {
  const f = props.risk.fragment?.trim()
  return f && f !== '[отсутствует в материале]'
})

const riskLabel = computed(() => {
  switch (props.risk.risk_level) {
    case 'high': return 'Высокий'
    case 'medium': return 'Средний'
    case 'low': return 'Низкий'
    default: return props.risk.risk_level
  }
})

const barColor = computed(() => {
  switch (props.risk.risk_level) {
    case 'high':   return 'var(--danger)'
    case 'medium': return 'var(--warning)'
    case 'low':    return '#CA8A04'
    default:       return 'var(--border)'
  }
})

const badgeClass = computed(() => {
  switch (props.risk.risk_level) {
    case 'high':   return 'badge-high'
    case 'medium': return 'badge-medium'
    case 'low':    return 'badge-low'
    default:       return 'bg-raised text-ink-faint'
  }
})
</script>

<style scoped>
.risk-card {
  transition: transform 150ms var(--ease-out, cubic-bezier(0.2, 0.7, 0.2, 1)),
              box-shadow 150ms var(--ease-out, cubic-bezier(0.2, 0.7, 0.2, 1)),
              border-color 150ms ease;
}
.risk-card:hover {
  box-shadow: var(--shadow-sm);
}
.risk-card-clickable {
  cursor: pointer;
}
.risk-card-clickable:hover {
  border-color: color-mix(in oklab, var(--accent) 40%, var(--border));
}

/* ─── Saturated severity badges ─── */
.badge-high {
  background: color-mix(in oklab, var(--danger) 18%, transparent);
  color: var(--danger);
}
.badge-medium {
  background: color-mix(in oklab, var(--warning) 20%, transparent);
  color: var(--warning);
}
.badge-low {
  background: color-mix(in oklab, #CA8A04 22%, transparent);
  color: #CA8A04;
}

/* ─── Фидбэк: разворачивание формы ───
   Анимируем grid-template-rows 1fr↔0fr — раскрытие точно по высоте контента,
   без «магического» max-height (он давал рывок в конце сворачивания). */
.fb-panel {
  display: grid;
  grid-template-rows: 1fr;
}
.fb-panel-inner {
  overflow: hidden;
  min-height: 0;
}
.fb-expand-enter-active {
  transition: grid-template-rows 260ms var(--ease-out, cubic-bezier(0.2, 0.7, 0.2, 1)),
              opacity 200ms ease;
}
.fb-expand-leave-active {
  transition: grid-template-rows 200ms var(--ease-out, cubic-bezier(0.2, 0.7, 0.2, 1)),
              opacity 150ms ease;
}
.fb-expand-enter-from,
.fb-expand-leave-to {
  grid-template-rows: 0fr;
  opacity: 0;
}

/* Галочка успеха — мягкий «pop» с лёгким перелётом. */
.fb-check {
  animation: fb-check-pop 240ms cubic-bezier(0.34, 1.3, 0.64, 1);
}
@keyframes fb-check-pop {
  0%   { transform: scale(0.2); opacity: 0; }
  60%  { transform: scale(1.12); opacity: 1; }
  100% { transform: scale(1); opacity: 1; }
}
</style>
