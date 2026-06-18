export default defineNuxtRouteMiddleware(async (to) => {
  // SSR отключён (nuxt.config.ts: ssr: false), middleware всегда на клиенте.
  const auth = useAuth()
  const isPublicAuthRoute = to.path === '/auth/login' || to.path === '/auth/register'
  // Правовые документы (оферта/политика/согласие) — публичные: доступны без
  // авторизации, в т.ч. модератору эквайринга по прямой ссылке.
  const isPublicRoute = isPublicAuthRoute || to.path.startsWith('/legal')

  await auth.init()

  if (!auth.isLoggedIn.value && !isPublicRoute) {
    return navigateTo(auth.buildLoginRedirect(to.fullPath), { replace: true })
  }

  if (auth.isLoggedIn.value && isPublicAuthRoute) {
    return navigateTo(auth.resolvePostAuthRedirect(to.query.next), { replace: true })
  }

  // Корень "/" — это не самостоятельный раздел; страница по умолчанию — анализ.
  // Редирект делаем тут, чтобы избежать промежуточной пустой страницы.
  if (to.path === '/') {
    return navigateTo('/analyze', { replace: true })
  }
})
