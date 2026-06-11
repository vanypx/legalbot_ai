export interface PlanInfo {
  slug: string
  name: string
  price: number // в копейках
  max_requests: number
  max_docs: number
  features: string[]
}

export interface CheckoutResponse {
  invoice_id?: string
  confirmation_url?: string
  // Даунгрейд: оплата не требуется, тариф сменится по окончании периода.
  scheduled?: boolean
  effective_at?: string
}

export interface PaymentItem {
  id: string
  plan_slug: string
  plan_name: string
  amount: number // в копейках
  currency: string
  status: 'pending' | 'paid' | 'canceled'
  purpose: 'initial' | 'renewal'
  created_at: string
  paid_at: string | null
}

export interface PaymentStatus {
  invoice_id: string
  status: 'pending' | 'paid' | 'canceled'
  paid_at?: string | null
}

export function formatPrice(kopecks: number): string {
  return `${(kopecks / 100).toLocaleString('ru-RU')} ₽`
}

export function usePayment() {
  const config = useRuntimeConfig()
  const api = config.public.apiBase

  async function fetchPlans(): Promise<PlanInfo[]> {
    return await $fetch<PlanInfo[]>(`${api}/billing/plans`, {
      credentials: 'include',
    })
  }

  // Создаёт счёт и возвращает URL платёжной формы Т-Кассы.
  // Редирект делает вызывающая страница (window.location.href).
  async function checkout(planSlug: string): Promise<CheckoutResponse> {
    return await $fetch<CheckoutResponse>(`${api}/billing/checkout`, {
      method: 'POST',
      credentials: 'include',
      body: { plan_slug: planSlug },
    })
  }

  async function fetchPayments(): Promise<PaymentItem[]> {
    return await $fetch<PaymentItem[]>(`${api}/billing/payments`, {
      credentials: 'include',
    })
  }

  async function fetchPaymentStatus(invoiceId: string): Promise<PaymentStatus> {
    return await $fetch<PaymentStatus>(`${api}/billing/payments/${invoiceId}`, {
      credentials: 'include',
    })
  }

  async function setAutoRenew(enabled: boolean): Promise<void> {
    await $fetch(`${api}/billing/auto-renew`, {
      method: 'POST',
      credentials: 'include',
      body: { enabled },
    })
  }

  async function cancelPlanChange(): Promise<void> {
    await $fetch(`${api}/billing/cancel-plan-change`, {
      method: 'POST',
      credentials: 'include',
    })
  }

  return { fetchPlans, checkout, fetchPayments, fetchPaymentStatus, setAutoRenew, cancelPlanChange }
}
