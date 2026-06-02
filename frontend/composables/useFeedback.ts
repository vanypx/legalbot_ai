import type { AdRisk } from './useAnalyze'

export interface RiskFeedbackPayload {
  rating?: '' | 'up' | 'down'
  label?: string
  comment?: string
}

// Сбор фидбэка пользователя по конкретному риску анализа — для будущего
// пополнения golden-set. В этой итерации только отправка (POST), без чтения.
export function useFeedback() {
  const api = useRuntimeConfig().public.apiBase

  // submitFeedback — отправляет отзыв по риску. risk передаём целиком (снимок),
  // чтобы запись была самодостаточной для последующей валидации.
  async function submitFeedback(
    analysisId: string,
    riskIndex: number,
    risk: AdRisk,
    payload: RiskFeedbackPayload,
  ): Promise<void> {
    await $fetch(`${api}/analyses/${analysisId}/feedback`, {
      method: 'POST',
      credentials: 'include',
      body: {
        risk_index: riskIndex,
        risk,
        rating: payload.rating ?? '',
        label: payload.label ?? '',
        comment: payload.comment ?? '',
      },
    })
  }

  return { submitFeedback }
}
