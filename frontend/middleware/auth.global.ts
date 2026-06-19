export default defineNuxtRouteMiddleware(async (to) => {
  // SSR отключён (nuxt.config.ts: ssr: false), middleware всегда на клиенте.
  const auth = useAuth()
  const isPublicAuthRoute = to.path === '/auth/login' || to.path === '/auth/register'
  // Публичные без авторизации: лендинг ("/"), правовые документы
  // (оферта/политика/согласие — в т.ч. модератору эквайринга по прямой ссылке).
  const isPublicRoute = isPublicAuthRoute || to.path === '/' || to.path.startsWith('/legal')

  await auth.init()

  if (!auth.isLoggedIn.value && !isPublicRoute) {
    return navigateTo(auth.buildLoginRedirect(to.fullPath), { replace: true })
  }

  if (auth.isLoggedIn.value && isPublicAuthRoute) {
    return navigateTo(auth.resolvePostAuthRedirect(to.query.next), { replace: true })
  }

  // Корень "/" — публичный лендинг, доступен всем (в т.ч. залогиненным:
  // у них в навбаре кнопка «Открыть приложение» → /analyze). Не редиректим.
})
