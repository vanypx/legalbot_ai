<template>
  <div class="lb-landing">
    <!-- ambient background -->
    <div class="bg-grid" aria-hidden="true"></div>
    <canvas id="lb-webgl" ref="webgl" aria-hidden="true"></canvas>
    <div class="orb orb-1" aria-hidden="true"></div>
    <div class="orb orb-2" aria-hidden="true"></div>
    <div class="noise" aria-hidden="true"></div>

    <nav>
      <div class="nav-in">
        <div class="logo"><span class="dot"></span>LegalBot<span style="color:var(--acc)">·</span>AI</div>
        <div class="nav-links">
          <a href="#problem">Проблема</a>
          <a href="#compliance">Комплаенс</a>
          <a href="#how">Как работает</a>
          <a href="#pricing">Тарифы</a>
          <NuxtLink v-if="isLoggedIn" to="/analyze" class="btn btn-primary" style="padding:10px 20px">Открыть приложение</NuxtLink>
          <NuxtLink v-else to="/auth/register" class="btn btn-primary" style="padding:10px 20px">Попробовать бесплатно</NuxtLink>
        </div>
      </div>
    </nav>

    <main class="wrap">
      <header class="hero">
        <span class="tag">⬡ Анализ рекламы по ФЗ-38 · ссылка на норму к каждому нарушению</span>
        <h1>Проверка рекламы<br><span class="grad">на нарушения ФЗ-38</span></h1>
        <p class="sub">LegalBot сканирует рекламный материал, находит каждое спорное место и даёт ссылку на конкретную статью закона. А ещё отвечает на вопросы по нормативке РФ — тоже со ссылками на источники.</p>
        <div class="hero-cta">
          <NuxtLink :to="isLoggedIn ? '/analyze' : '/auth/register'" class="btn btn-primary">
            {{ isLoggedIn ? 'Открыть приложение' : 'Начать бесплатно →' }}
          </NuxtLink>
          <a href="#compliance" class="btn btn-ghost">Открыть демо-сканер</a>
        </div>
        <p class="micro">Бесплатный тариф · без карты · данные обрабатываются в РФ (ФЗ-242)</p>

        <div class="terminal">
          <div class="term-bar"><span class="c c1"></span><span class="c c2"></span><span class="c c3"></span><span>legalbot — анализ рекламы</span></div>
          <div class="term-body">
            <div class="q">Инвестируйте с нами — гарантируем доходность 25% годовых, нулевой риск.</div>
            <div class="a">Нарушение: гарантия доходности и заявление об отсутствии риска в рекламе финансовых услуг. Уберите обещание дохода и добавьте предупреждение о рисках.</div>
            <div style="margin-top:14px">
              <span class="cite">→ ч. 4 ст. 28 ФЗ-38</span>
              <span class="cite">→ ч. 3 ст. 5 ФЗ-38</span>
              <span class="cite">→ ч. 7 ст. 5 ФЗ-38</span>
            </div>
          </div>
        </div>
      </header>

      <div class="stats reveal">
        <div class="stat"><b>ФЗ-38</b><span>проверка рекламы на нарушения</span></div>
        <div class="stat"><b>Норма</b><span>ссылка на статью к каждому замечанию</span></div>
        <div class="stat"><b>Минуты</b><span>отчёт вместо переписки днями</span></div>
        <div class="stat"><b>В РФ</b><span>данные обрабатываются в России</span></div>
      </div>

      <section id="problem">
        <div class="eyebrow reveal">Проблема</div>
        <h2 class="reveal">Штраф за рекламу прилетает уже после публикации — а проверка ручная и долгая</h2>
        <p class="lead reveal">Ненадлежащая реклама — это штрафы и предписания ФАС, а для финансовых услуг ещё и внимание ЦБ. Согласование формулировок между маркетингом и юристом тянется днями, и что-то всё равно проскакивает. LegalBot проверяет материал до публикации.</p>
        <div class="cards">
          <div class="card reveal tilt"><div class="tilt-glow"></div><div class="tilt-inner"><svg class="svg-ic" style="margin-bottom:16px" viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg><h3>Согласование тянется днями</h3><p>Маркетинг и юрист пересылают правки по почте — проверка одного материала занимает дни.</p></div></div>
          <div class="card reveal tilt"><div class="tilt-glow"></div><div class="tilt-inner"><svg class="svg-ic" style="margin-bottom:16px" viewBox="0 0 24 24"><path d="M12 2 2 7v6c0 5 4 8.5 10 11 6-2.5 10-6 10-11V7L12 2z"/><path d="M9 9l6 6M15 9l-6 6"/></svg><h3>Штраф уже после публикации</h3><p>Ненадлежащая реклама оборачивается штрафами и предписаниями. В финансовой сфере цена ошибки особенно высока.</p></div></div>
          <div class="card reveal tilt"><div class="tilt-glow"></div><div class="tilt-inner"><svg class="svg-ic" style="margin-bottom:16px" viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg><h3>Легко упустить нарушение</h3><p>Нюансы ФЗ-38 (ст. 5, ст. 28) трудно держать в голове — спорная формулировка проскакивает незаметно.</p></div></div>
        </div>
      </section>

      <section id="compliance">
        <div class="eyebrow reveal">Главное · проверка рекламы по ФЗ-38</div>
        <h2 class="reveal">Проверка рекламных материалов на нарушения ФЗ-38 «О рекламе» — за секунды</h2>
        <p class="lead reveal">Один штраф за ненадлежащую рекламу финансовых услуг дороже годовой подписки. LegalBot сканирует рекламный материал, находит спорные формулировки и даёт ссылку на норму. Удобно для маркетинга и комплаенса — например, в финансовой сфере.</p>

        <div class="cmp-hero reveal">
          <div class="cmp-banner">
            <svg class="svg-ic" style="width:20px;height:20px;stroke:var(--acc-warm)" viewBox="0 0 24 24"><path d="M12 9v4M12 17h.01M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/></svg>
            <span><b>Демонстрация.</b> Это упрощённый клиентский пример. В продукте проверку выполняет ИИ-модель по базе НПА.</span>
          </div>
          <div class="scanner">
            <div class="scan-input">
              <label class="scan-label" for="scanText">Рекламный материал</label>
              <textarea id="scanText" ref="scanText" class="scan-text" aria-label="Текст рекламного материала для проверки">Инвестируйте с нами — гарантируем доходность 25% годовых! Наша управляющая компания предлагает уникальную стратегию с нулевым риском потери капитала. Рекомендуем прямо сейчас купить акции технологического сектора — рынок не может упасть в ближайшие 12 месяцев.</textarea>
              <button id="scanBtn" ref="scanBtn" class="btn btn-primary scan-run" aria-label="Запустить проверку рекламы" @click="runScan">
                <svg class="svg-ic" style="width:18px;height:18px;stroke:#04140f" viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg>
                Проверить рекламу
              </button>
            </div>
            <div class="scan-out" aria-live="polite" v-html="scanHtml"></div>
          </div>
        </div>

        <div class="cards" style="margin-top:32px">
          <div class="card reveal tilt"><div class="tilt-glow"></div><div class="tilt-inner">
            <svg class="svg-ic" style="margin-bottom:14px" viewBox="0 0 24 24"><path d="M9 12l2 2 4-4M21 12c0 4.97-4.03 9-9 9s-9-4.03-9-9 4.03-9 9-9c1.5 0 2.9.37 4.15 1.02"/></svg>
            <h3>Каждое замечание — с нормой</h3><p>Не «похоже на нарушение», а ссылка на конкретную статью ФЗ-38 (включая ст. 28 — реклама финансовых услуг) с пояснением.</p>
          </div></div>
          <div class="card reveal tilt"><div class="tilt-glow"></div><div class="tilt-inner">
            <svg class="svg-ic" style="margin-bottom:14px" viewBox="0 0 24 24"><path d="M12 2 4 5v6c0 5 3.5 8.5 8 11 4.5-2.5 8-6 8-11V5l-8-3z"/></svg>
            <h3>Меньше риска штрафа</h3><p>Помогает выявить гарантии доходности, заявления о «нулевом риске» и прогнозы без оговорок до публикации материала.</p>
          </div></div>
          <div class="card reveal tilt"><div class="tilt-glow"></div><div class="tilt-inner">
            <svg class="svg-ic" style="margin-bottom:14px" viewBox="0 0 24 24"><path d="M13 2 3 14h7l-1 8 10-12h-7l1-8z"/></svg>
            <h3>Отчёт за минуты</h3><p>То, на что у юриста и маркетинга уходит переписка днями, материал проходит за минуты — с отчётом, который можно сохранить.</p>
          </div></div>
        </div>
      </section>

      <section id="how">
        <div class="eyebrow reveal">Как это работает</div>
        <h2 class="reveal">Как LegalBot находит нарушения и нормы</h2>
        <p class="lead reveal">Под капотом — RAG-конвейер с гибридным поиском. И проверка рекламы, и ответы по нормативке строятся только на найденных документах и снабжаются проверяемыми ссылками на НПА.</p>

        <div class="feature reveal">
          <div class="feat-text">
            <h3>Поиск по смыслу, а не по словам</h3>
            <p>Опишите фабулу дела обычным языком — система найдёт релевантную норму, даже если в тексте нет точных ключевых слов.</p>
            <ul class="feat-list">
              <li>Гибридный поиск: плотные эмбеддинги (pgvector) + полнотекстовый поиск по русскому языку</li>
              <li>Слияние результатов через RRF (Reciprocal Rank Fusion)</li>
              <li>Эмбеддинги Yandex Foundation Models — вычисляются на территории РФ</li>
            </ul>
          </div>
          <div class="feat-visual">
            <div class="pipe">
              <span class="node">Запрос или материал</span><span class="arrow">→</span><span class="node">Эмбеддинг (Yandex, РФ)</span><br>
              <span class="arrow">↓</span><br>
              <span class="node">pgvector (dense)</span><span class="arrow">+</span><span class="node">FTS (RU)</span><span class="arrow">→ RRF</span><br>
              <span class="arrow">↓</span><br>
              <span class="node" style="border-color:var(--acc);color:var(--acc)">Результат + ссылки на нормы</span>
            </div>
          </div>
        </div>

        <div class="feature reveal">
          <div class="feat-text">
            <h3>Ссылка на норму к каждому выводу</h3>
            <p>Будь то нарушение в рекламе или ответ на правовой вопрос — вывод строится только на найденных документах, и каждый пункт подкреплён ссылкой на статью.</p>
            <ul class="feat-list">
              <li>Указание нормы к каждому замечанию — можно проверить за секунды</li>
              <li>Проверка рекламных материалов и черновики позиций со ссылками</li>
              <li>Мы не используем ваши запросы и материалы для обучения моделей</li>
            </ul>
          </div>
          <div class="feat-visual">
            <div class="pipe" style="line-height:2.4">
              <span style="color:var(--ink)">Найденное нарушение</span><br>
              <span class="cite">→ ч. 4 ст. 28 ФЗ-38</span><br>
              <span class="cite">→ ч. 3 ст. 5 ФЗ-38</span><br>
              <span class="cite">→ ч. 7 ст. 5 ФЗ-38</span><br><br>
              <span style="color:var(--acc)">↳ каждая ссылка проверяема</span>
            </div>
          </div>
        </div>
      </section>

      <section id="compare">
        <div class="eyebrow reveal">Сравнение</div>
        <h2 class="reveal">Почему не классическая СПС и не обычный ChatGPT</h2>
        <p class="lead reveal">&nbsp;</p>
        <div class="cmp-wrap reveal">
          <table class="cmp">
          <tbody>
          <tr><th></th><th>Классическая СПС</th><th>ChatGPT / Claude</th><th class="us-col">LegalBot AI</th></tr>
          <tr><td>Проверка рекламы по ФЗ-38</td><td>—</td><td>—</td><td class="us us-col">✓ со ссылкой на норму</td></tr>
          <tr><td>Ссылки на реальные НПА</td><td>✓</td><td>часто выдуманные</td><td class="us us-col">✓ проверяемые</td></tr>
          <tr><td>Защита от галлюцинаций</td><td>✓</td><td>—</td><td class="us us-col">✓ RAG-grounding</td></tr>
          <tr><td>Поиск по смыслу дела</td><td>—</td><td>✓</td><td class="us us-col">✓</td></tr>
          <tr><td>Данные обрабатываются в РФ</td><td>✓</td><td>—</td><td class="us us-col">✓ Yandex FM</td></tr>
          </tbody>
          </table>
        </div>
      </section>

      <section id="pricing">
        <div class="eyebrow reveal">Тарифы</div>
        <h2 class="reveal">Начни бесплатно. Без карты.</h2>
        <p class="lead reveal">Попробуй ядро продукта без обязательств, переходи на платный тариф, когда почувствуешь экономию времени.</p>
        <div class="tiers">
          <div class="tier reveal">
            <h3>Free</h3>
            <div class="price">0 ₽<small>/мес</small></div>
            <ul>
              <li>Проверка рекламы по ФЗ-38</li>
              <li>Поиск по нормативке со ссылками</li>
              <li>10 запросов в месяц</li>
            </ul>
            <NuxtLink to="/auth/register" class="btn btn-ghost">Начать бесплатно</NuxtLink>
          </div>
          <div class="tier hot reveal">
            <h3>Профессиональный</h3>
            <div class="price">1 990 ₽<small>/мес</small></div>
            <ul>
              <li>100 запросов в месяц</li>
              <li>Проверка рекламы по ФЗ-38 со ссылками</li>
              <li>Экспорт отчётов в PDF</li>
              <li>История проверок и диалогов</li>
            </ul>
            <NuxtLink to="/auth/register" class="btn btn-primary">Попробовать Pro</NuxtLink>
          </div>
          <div class="tier reveal">
            <h3>Корпоративный</h3>
            <div class="price">По запросу</div>
            <ul>
              <li>Командные места</li>
              <li>Интеграции с внутренними системами</li>
              <li>SLA и приоритетная поддержка</li>
            </ul>
            <a href="mailto:support@legalbot-ai.ru" class="btn btn-ghost">Связаться</a>
          </div>
        </div>
        <div class="trust">
          <span class="chip"><b>ФЗ-152</b> персональные данные</span>
          <span class="chip"><b>ФЗ-242</b> данные в РФ</span>
          <span class="chip">без трансграничной передачи</span>
          <span class="chip">не обучаем модели на ваших данных</span>
        </div>
      </section>

      <section id="faq">
        <div class="eyebrow reveal">Вопросы</div>
        <h2 class="reveal">Частые вопросы</h2>
        <div class="faq-list">
          <div v-for="(item, i) in faq" :key="i" class="faq-item reveal">
            <h3>{{ item.q }}</h3>
            <p>{{ item.a }}</p>
          </div>
        </div>
      </section>

      <section id="cta">
        <div class="final reveal">
          <span class="tag">⬡ Бесплатно · без карты · ссылка на норму к каждому замечанию</span>
          <h2>Попробуйте LegalBot AI прямо сейчас</h2>
          <p class="lead" style="margin:0 auto 24px;text-align:center">Проверка рекламы на нарушения ФЗ-38 и ответы по нормативке РФ со ссылками на источники. Регистрация за минуту, карта не нужна.</p>
          <div class="hero-cta" style="justify-content:center">
            <NuxtLink :to="isLoggedIn ? '/analyze' : '/auth/register'" class="btn btn-primary">
              {{ isLoggedIn ? 'Открыть приложение' : 'Начать бесплатно →' }}
            </NuxtLink>
            <NuxtLink v-if="!isLoggedIn" to="/auth/login" class="btn btn-ghost">Войти</NuxtLink>
          </div>
        </div>
      </section>
    </main>

    <footer>
      <div class="logo" style="justify-content:center;margin-bottom:10px"><span class="dot"></span>LegalBot·AI</div>
      <div class="foot-links">
        <NuxtLink to="/legal/offer">Договор-оферта</NuxtLink>
        <NuxtLink to="/legal/privacy">Политика конфиденциальности</NuxtLink>
        <NuxtLink to="/legal/consent">Согласие на обработку ПДн</NuxtLink>
      </div>
      <div class="foot-req">
        ИП Якубовский И. А. · ОГРНИП 326774600352712 · ИНН 501906442998 ·
        <a href="mailto:support@legalbot-ai.ru">support@legalbot-ai.ru</a>
      </div>
      <p class="disclaimer">LegalBot AI — инструмент поддержки юриста, а не замена юридической консультации. Ответы носят информационный характер; финальные правовые решения принимает квалифицированный специалист. Все источники подлежат самостоятельной проверке.</p>
      <div style="margin-top:18px;font-family:var(--mono);font-size:.75rem">© {{ year }} LegalBot AI</div>
    </footer>
  </div>
</template>

<script setup lang="ts">
const { isLoggedIn } = useAuth()
const year = new Date().getFullYear()

const faq = [
  { q: 'Что LegalBot делает с рекламой?', a: 'Сканирует рекламный материал на соответствие ФЗ-38 «О рекламе» (включая ст. 28 — реклама финансовых услуг), находит спорные формулировки и приводит ссылку на конкретную норму — ещё до публикации.' },
  { q: 'Отвечает ли он на правовые вопросы?', a: 'Да. Помимо проверки рекламы, отвечает на вопросы по нормативке РФ и сопровождает каждый тезис ссылкой на статью НПА (технология RAG — ответ строится только из найденных документов).' },
  { q: 'Где обрабатываются данные?', a: 'На территории Российской Федерации. Генерация ответов и вычисление эмбеддингов выполняются средствами Yandex Foundation Models в РФ; трансграничная передача данных не производится (ФЗ-242).' },
  { q: 'Это бесплатно?', a: 'Есть бесплатный тариф (10 запросов в месяц) без привязки карты. Тариф «Профессиональный» — 1 990 ₽ в месяц со 100 запросами и расширенными возможностями.' },
  { q: 'Чем это отличается от ChatGPT?', a: 'Обычные чат-боты часто выдумывают статьи и реквизиты решений. LegalBot опирается только на найденную нормативку и приводит проверяемые ссылки на источники.' },
]

useSeoMeta({
  title: 'Проверка рекламы на нарушения ФЗ-38',
  description: 'LegalBot AI находит нарушения в рекламе по ФЗ-38 «О рекламе» со ссылкой на норму к каждому замечанию, а также отвечает на вопросы по нормативке РФ со ссылками на источники. Данные обрабатываются в РФ.',
  ogTitle: 'LegalBot AI — проверка рекламы на нарушения ФЗ-38',
  ogDescription: 'Находит нарушения в рекламе по ФЗ-38 со ссылкой на норму, а также отвечает по нормативке РФ со ссылками на источники. Бесплатный тариф, без карты, данные в РФ.',
  ogType: 'website',
  ogUrl: 'https://legalbot-ai.ru/',
  ogImage: 'https://legalbot-ai.ru/og-image.png',
  ogSiteName: 'LegalBot AI',
  ogLocale: 'ru_RU',
  twitterCard: 'summary_large_image',
  twitterTitle: 'LegalBot AI — проверка рекламы на нарушения ФЗ-38',
  twitterDescription: 'Находит нарушения в рекламе по ФЗ-38 со ссылкой на норму, а также отвечает по нормативке РФ со ссылками на источники.',
  twitterImage: 'https://legalbot-ai.ru/og-image.png',
})

const jsonLd = {
  '@context': 'https://schema.org',
  '@graph': [
    {
      '@type': 'Organization',
      name: 'LegalBot AI',
      url: 'https://legalbot-ai.ru/',
      email: 'support@legalbot-ai.ru',
      contactPoint: { '@type': 'ContactPoint', email: 'support@legalbot-ai.ru', contactType: 'customer support' },
    },
    {
      '@type': 'SoftwareApplication',
      name: 'LegalBot AI',
      applicationCategory: 'BusinessApplication',
      operatingSystem: 'Web',
      url: 'https://legalbot-ai.ru/',
      description: 'Проверка рекламы на нарушения ФЗ-38 со ссылкой на норму, а также ответы по нормативке РФ со ссылками на источники.',
      offers: [
        { '@type': 'Offer', name: 'Free', price: '0', priceCurrency: 'RUB' },
        { '@type': 'Offer', name: 'Профессиональный', price: '1990', priceCurrency: 'RUB' },
      ],
    },
    {
      '@type': 'FAQPage',
      mainEntity: faq.map((f) => ({
        '@type': 'Question',
        name: f.q,
        acceptedAnswer: { '@type': 'Answer', text: f.a },
      })),
    },
  ],
}

useHead({
  link: [{ rel: 'canonical', href: 'https://legalbot-ai.ru/' }],
  meta: [{ name: 'theme-color', content: '#05060a' }],
  script: [{ type: 'application/ld+json', innerHTML: JSON.stringify(jsonLd) }],
})

// ─── Демо-сканер рекламы (клиентский пример, бэкенд не вызывается) ───
const webgl = ref<HTMLCanvasElement | null>(null)
const scanText = ref<HTMLTextAreaElement | null>(null)
const scanBtn = ref<HTMLButtonElement | null>(null)
const scanHtml = ref(
  '<div class="scan-placeholder">⬡ Нажми «Проверить рекламу»,<br>чтобы увидеть отчёт со ссылками на нормы ФЗ-38</div>',
)

interface Rule { re: RegExp; tag: string; title: string; quote: string; norms: string[] }
const rules: Rule[] = [
  { re: /гарант|guarantee/i, tag: 'CRITICAL', title: 'Гарантия доходности', quote: '«гарантируем доходность…»', norms: ['ч. 4 ст. 28 ФЗ-38', 'ч. 3 ст. 5 ФЗ-38'] },
  { re: /нулев|без риск|нет риск|без потер/i, tag: 'CRITICAL', title: 'Заявление об отсутствии риска', quote: '«нулевой риск потери капитала»', norms: ['ч. 4 ст. 28 ФЗ-38', 'ч. 7 ст. 5 ФЗ-38'] },
  { re: /рекоменд|купит[ьеи] акци|лучшая инвест/i, tag: 'HIGH', title: 'Необоснованная инвестрекомендация', quote: '«рекомендуем купить акции…»', norms: ['ч. 3 ст. 5 ФЗ-38'] },
  { re: /не может упасть|стабильно|всегда работа|рынок не/i, tag: 'HIGH', title: 'Прогноз роста без оговорок', quote: '«рынок не может упасть»', norms: ['ч. 4 ст. 28 ФЗ-38'] },
  { re: /.*/, tag: 'WARN', title: 'Нет обязательного предупреждения о рисках', quote: 'отсутствует оговорка о том, что доходность в прошлом не гарантирует доходности в будущем', norms: ['ч. 7 ст. 5 ФЗ-38', 'ч. 1 ст. 28 ФЗ-38'] },
]

const esc = (s: string) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c] as string))

function runScan() {
  const txt = scanText.value?.value ?? ''
  const hits = rules.filter((r) => r.re.test(txt))
  const crit = hits.filter((h) => h.tag === 'CRITICAL').length
  if (scanBtn.value) scanBtn.value.disabled = true
  scanHtml.value = '<div class="scan-placeholder">Сканирую по ФЗ-38…</div>'
  window.setTimeout(() => {
    let html = `<div class="risk-badge risk-critical">⚠ Риск: ${crit ? 'CRITICAL' : 'MEDIUM'}</div>` +
      `<div class="scan-summary">Найдено замечаний: <b style="color:#ff6b7a">${hits.length}</b>. Материал не рекомендуется публиковать в текущем виде.</div>`
    hits.forEach((h, i) => {
      html += `<div class="viol" style="animation-delay:${i * 90}ms"><div class="viol-head"><span class="viol-tag">#${i + 1} ${h.tag}</span>${esc(h.title)}</div>` +
        `<div class="viol-quote">${esc(h.quote)}</div>` +
        `<div class="viol-norms">${h.norms.map((n) => `<span class="norm">→ ${esc(n)}</span>`).join('')}</div></div>`
    })
    const normCount = new Set(hits.flatMap((h) => h.norms)).size
    html += `<div class="scan-meta"><div><b>${hits.length}</b>замечаний</div><div><b>${normCount}</b>норм затронуто</div><div><b>~1.4с</b>проверка</div></div>`
    scanHtml.value = html
    if (scanBtn.value) scanBtn.value.disabled = false
  }, 650)
}

// ─── Анимации (client-only, с гвардом prefers-reduced-motion) ───
let webglCleanup: (() => void) | null = null
let webglDisposed = false
onBeforeUnmount(() => { webglDisposed = true; webglCleanup?.() })

onMounted(() => {
  const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches

  // reveal-on-scroll
  const io = new IntersectionObserver(
    (es) => es.forEach((e) => { if (e.isIntersecting) { e.target.classList.add('in'); io.unobserve(e.target) } }),
    { threshold: 0.12 },
  )
  document.querySelectorAll('.lb-landing .reveal').forEach((el, i) => {
    ;(el as HTMLElement).style.transitionDelay = `${(i % 4) * 60}ms`
    io.observe(el)
  })

  if (reduce) return

  // 3D tilt на карточках
  document.querySelectorAll<HTMLElement>('.lb-landing .tilt').forEach((card) => {
    const glow = card.querySelector<HTMLElement>('.tilt-glow')
    card.addEventListener('mousemove', (e) => {
      const r = card.getBoundingClientRect()
      const px = (e.clientX - r.left) / r.width
      const py = (e.clientY - r.top) / r.height
      card.style.transform = `perspective(900px) rotateY(${(px - 0.5) * 12}deg) rotateX(${(0.5 - py) * 12}deg) translateZ(8px)`
      if (glow) { glow.style.setProperty('--mx', `${px * 100}%`); glow.style.setProperty('--my', `${py * 100}%`) }
    })
    card.addEventListener('mouseleave', () => { card.style.transform = '' })
  })

  // WebGL-сцена (Three.js, бандлится локально — не внешний CDN): облако частиц
  // + два каркасных икосаэдра. Камера реагирует на курсор и скролл; частицы
  // («звёзды») и «планета» смещаются вместе с ней. Порт оригинала продакта.
  const canvas = webgl.value
  if (!canvas) return
  // Скролл происходит внутри контейнера .lb-landing (overflow-y-auto), а не у window.
  const scroller = canvas.parentElement as HTMLElement | null

  ;(async () => {
    const THREE = await import('three')
    if (webglDisposed || !canvas) return

    const renderer = new THREE.WebGLRenderer({ canvas, alpha: true, antialias: true })
    renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2))

    const scene = new THREE.Scene()
    const cam = new THREE.PerspectiveCamera(60, window.innerWidth / window.innerHeight, 0.1, 1000)
    cam.position.z = 420

    // облако частиц
    const N = 900
    const geo = new THREE.BufferGeometry()
    const pos = new Float32Array(N * 3)
    for (let i = 0; i < N; i++) {
      pos[i * 3] = (Math.random() - 0.5) * 900
      pos[i * 3 + 1] = (Math.random() - 0.5) * 700
      pos[i * 3 + 2] = (Math.random() - 0.5) * 600
    }
    geo.setAttribute('position', new THREE.BufferAttribute(pos, 3))
    const ptsMat = new THREE.PointsMaterial({ color: 0x3ef5c9, size: 2.2, transparent: true, opacity: 0.7, blending: THREE.AdditiveBlending })
    const pts = new THREE.Points(geo, ptsMat)
    scene.add(pts)

    // каркасный икосаэдр — «ядро»
    const core = new THREE.Mesh(
      new THREE.IcosahedronGeometry(120, 1),
      new THREE.MeshBasicMaterial({ color: 0x5b8cff, wireframe: true, transparent: true, opacity: 0.32 }),
    )
    scene.add(core)
    const core2 = new THREE.Mesh(
      new THREE.IcosahedronGeometry(70, 0),
      new THREE.MeshBasicMaterial({ color: 0x3ef5c9, wireframe: true, transparent: true, opacity: 0.5 }),
    )
    scene.add(core2)

    let mx = 0, my = 0, sy = 0, raf = 0
    const onMouse = (e: MouseEvent) => { mx = e.clientX / window.innerWidth - 0.5; my = e.clientY / window.innerHeight - 0.5 }
    const onScroll = () => { sy = scroller ? scroller.scrollTop : window.scrollY }
    const resize = () => {
      renderer.setSize(window.innerWidth, window.innerHeight)
      cam.aspect = window.innerWidth / window.innerHeight
      cam.updateProjectionMatrix()
    }
    resize()
    window.addEventListener('mousemove', onMouse)
    ;(scroller ?? window).addEventListener('scroll', onScroll, { passive: true })
    window.addEventListener('resize', resize)

    const loop = (ms: number) => {
      const t = ms * 0.0004
      pts.rotation.y = t * 0.5; pts.rotation.x = t * 0.2
      core.rotation.y = t * 1.2; core.rotation.x = t * 0.6
      core2.rotation.y = -t * 1.6; core2.rotation.z = t * 0.8
      cam.position.x += (mx * 120 - cam.position.x) * 0.04
      cam.position.y += (-my * 100 - sy * 0.15 - cam.position.y) * 0.04
      cam.lookAt(0, 0, 0)
      renderer.render(scene, cam)
      raf = requestAnimationFrame(loop)
    }
    raf = requestAnimationFrame(loop)

    webglCleanup = () => {
      cancelAnimationFrame(raf)
      window.removeEventListener('mousemove', onMouse)
      ;(scroller ?? window).removeEventListener('scroll', onScroll)
      window.removeEventListener('resize', resize)
      geo.dispose(); ptsMat.dispose()
      core.geometry.dispose(); (core.material as THREE.Material).dispose()
      core2.geometry.dispose(); (core2.material as THREE.Material).dispose()
      renderer.dispose()
    }
  })()
})
</script>

<style scoped>
/* ── Палитра лендинга — на корне (.lb-landing), не на :root,
      чтобы не пересекаться с токенами приложения ── */
.lb-landing {
  --bg: #05060a;
  --bg-soft: #0b0e16;
  --ink: #eaf0ff;
  --ink-dim: #8a93ad;
  --line: rgba(120, 140, 200, .14);
  --acc: #3ef5c9;
  --acc-2: #5b8cff;
  --acc-warm: #ffb347;
  --glow: rgba(62, 245, 201, .45);
  /* Manrope/JetBrains Mono — с кириллицей, self-host (Sora/Space Mono кириллицы не имеют) */
  --mono: 'JetBrains Mono', ui-monospace, monospace;
  --sans: 'Manrope', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;

  position: relative;
  height: 100%;
  overflow-y: auto;
  overflow-x: hidden;
  background: var(--bg);
  color: var(--ink);
  font-family: var(--sans);
  line-height: 1.5;
  -webkit-font-smoothing: antialiased;
  scroll-behavior: smooth;
  /* Неоновый скроллбар (Firefox) */
  scrollbar-width: thin;
  scrollbar-color: var(--acc) transparent;
}

/* Неоновый скроллбар лендинга (WebKit) — основной контейнер, таблица, textarea */
.lb-landing::-webkit-scrollbar,
.cmp-wrap::-webkit-scrollbar,
.scan-text::-webkit-scrollbar { width: 10px; height: 10px; }
.lb-landing::-webkit-scrollbar-track,
.cmp-wrap::-webkit-scrollbar-track,
.scan-text::-webkit-scrollbar-track { background: transparent; }
.lb-landing::-webkit-scrollbar-thumb,
.cmp-wrap::-webkit-scrollbar-thumb,
.scan-text::-webkit-scrollbar-thumb { background: var(--acc); border-radius: 6px; }
.lb-landing::-webkit-scrollbar-thumb:hover,
.cmp-wrap::-webkit-scrollbar-thumb:hover,
.scan-text::-webkit-scrollbar-thumb:hover { background: #66f7d6; }
.cmp-wrap, .scan-text { scrollbar-width: thin; scrollbar-color: var(--acc) transparent; }
.lb-landing * { box-sizing: border-box; }

.bg-grid {
  position: fixed; inset: 0; z-index: 0; pointer-events: none;
  background-image:
    linear-gradient(var(--line) 1px, transparent 1px),
    linear-gradient(90deg, var(--line) 1px, transparent 1px);
  background-size: 64px 64px;
  -webkit-mask-image: radial-gradient(ellipse 90% 70% at 50% 0%, #000 30%, transparent 80%);
  mask-image: radial-gradient(ellipse 90% 70% at 50% 0%, #000 30%, transparent 80%);
  opacity: .5;
}
#lb-webgl { position: fixed; inset: 0; z-index: 0; pointer-events: none; opacity: .9; }
.orb { position: fixed; border-radius: 50%; filter: blur(90px); z-index: 0; pointer-events: none; opacity: .5; }
.orb-1 { width: 520px; height: 520px; background: radial-gradient(circle, var(--acc), transparent 70%); top: -160px; right: -120px; animation: float 14s ease-in-out infinite; }
.orb-2 { width: 460px; height: 460px; background: radial-gradient(circle, var(--acc-2), transparent 70%); bottom: 8%; left: -160px; animation: float 18s ease-in-out infinite reverse; }
@keyframes float { 0%, 100% { transform: translate(0, 0); } 50% { transform: translate(30px, 40px); } }
.noise {
  position: fixed; inset: 0; z-index: 1; pointer-events: none; opacity: .04;
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='120' height='120'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.85' numOctaves='3'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E");
}
.wrap { position: relative; z-index: 2; max-width: 1180px; margin: 0 auto; padding: 0 28px; }

/* nav */
nav { position: sticky; top: 0; z-index: 50; backdrop-filter: blur(14px); background: rgba(5, 6, 10, .6); border-bottom: 1px solid var(--line); }
.nav-in { display: flex; align-items: center; justify-content: space-between; padding: 18px 28px; max-width: 1180px; margin: 0 auto; }
.logo { display: flex; align-items: center; gap: 10px; font-weight: 800; font-size: 1.15rem; letter-spacing: -.02em; }
.logo .dot { width: 10px; height: 10px; border-radius: 50%; background: var(--acc); box-shadow: 0 0 16px var(--glow); animation: pulse 2.4s infinite; }
@keyframes pulse { 0%, 100% { transform: scale(1); opacity: 1; } 50% { transform: scale(1.4); opacity: .6; } }
.nav-links { display: flex; gap: 30px; align-items: center; }
.nav-links a { color: var(--ink-dim); text-decoration: none; font-size: .92rem; transition: color .2s; }
.nav-links a:hover { color: var(--ink); }

.btn { font-family: var(--sans); font-weight: 600; border: none; cursor: pointer; border-radius: 12px; padding: 13px 24px; font-size: .95rem; transition: transform .18s, box-shadow .25s; text-decoration: none; display: inline-block; }
.btn-primary { background: var(--acc); color: #04140f; box-shadow: 0 0 0 0 var(--glow); }
.btn-primary:hover { transform: translateY(-2px); box-shadow: 0 12px 38px -8px var(--glow); }
.btn-ghost { background: transparent; color: var(--ink); border: 1px solid var(--line); }
.btn-ghost:hover { border-color: var(--acc); color: var(--acc); }

/* hero */
.hero { padding: 96px 0 80px; text-align: center; }
.tag { display: inline-flex; align-items: center; gap: 8px; font-family: var(--mono); font-size: .78rem; color: var(--acc); border: 1px solid var(--line); border-radius: 999px; padding: 7px 16px; margin-bottom: 30px; background: rgba(62, 245, 201, .05); text-transform: uppercase; letter-spacing: .1em; }
h1 { font-size: clamp(2.6rem, 6vw, 4.8rem); font-weight: 800; letter-spacing: -.035em; line-height: 1.02; margin: 0 0 24px; }
h1 .grad { background: linear-gradient(120deg, var(--acc), var(--acc-2)); -webkit-background-clip: text; background-clip: text; color: transparent; }
.sub { font-size: clamp(1.05rem, 2vw, 1.3rem); color: var(--ink-dim); max-width: 680px; margin: 0 auto 40px; font-weight: 300; }
.hero-cta { display: flex; gap: 16px; justify-content: center; flex-wrap: wrap; }
.micro { font-family: var(--mono); font-size: .78rem; color: var(--ink-dim); margin-top: 20px; }

/* terminal demo */
.terminal { max-width: 760px; margin: 64px auto 0; text-align: left; border: 1px solid var(--line); border-radius: 18px; overflow: hidden; background: var(--bg-soft); box-shadow: 0 40px 120px -40px rgba(0, 0, 0, .8); }
.term-bar { display: flex; align-items: center; gap: 8px; padding: 14px 18px; border-bottom: 1px solid var(--line); background: rgba(255, 255, 255, .02); }
.term-bar .c { width: 11px; height: 11px; border-radius: 50%; }
.c1 { background: #ff5f57; } .c2 { background: #febc2e; } .c3 { background: #28c840; }
.term-bar span:last-child { margin-left: 10px; font-family: var(--mono); font-size: .78rem; color: var(--ink-dim); }
.term-body { padding: 26px; font-family: var(--mono); font-size: .9rem; line-height: 1.75; }
.q { color: var(--ink); }
.q::before { content: '> '; color: var(--acc); }
.a { color: var(--ink-dim); margin-top: 14px; }
.cite { display: inline-block; margin-top: 10px; color: var(--acc); border: 1px solid rgba(62, 245, 201, .3); border-radius: 8px; padding: 4px 10px; font-size: .78rem; background: rgba(62, 245, 201, .06); }
.cite + .cite { margin-left: 8px; }

/* stats strip */
.stats { display: grid; grid-template-columns: repeat(4, 1fr); gap: 24px; margin: 88px 0; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); padding: 44px 0; }
.stat { text-align: center; }
.stat b { display: block; font-size: 1.9rem; font-weight: 800; background: linear-gradient(120deg, var(--acc), var(--acc-2)); -webkit-background-clip: text; background-clip: text; color: transparent; }
.stat span { color: var(--ink-dim); font-size: .88rem; }

/* sections */
section { padding: 80px 0; }
.eyebrow { font-family: var(--mono); font-size: .8rem; color: var(--acc); text-transform: uppercase; letter-spacing: .14em; margin-bottom: 14px; }
h2 { font-size: clamp(1.9rem, 4vw, 2.8rem); font-weight: 700; letter-spacing: -.03em; margin: 0 0 18px; max-width: 680px; }
.lead { color: var(--ink-dim); font-size: 1.08rem; max-width: 620px; font-weight: 300; margin-bottom: 48px; }

/* problem cards */
.cards { display: grid; grid-template-columns: repeat(3, 1fr); gap: 20px; }
.card { border: 1px solid var(--line); border-radius: 18px; padding: 30px; background: linear-gradient(180deg, rgba(255, 255, 255, .025), transparent); transition: transform .25s, border-color .25s; position: relative; }
.card:hover { border-color: rgba(62, 245, 201, .35); }
.card h3 { font-size: 1.15rem; font-weight: 600; margin: 0 0 10px; }
.card p { color: var(--ink-dim); font-size: .94rem; font-weight: 300; }

/* tilt */
.tilt { transform-style: preserve-3d; transition: transform .15s ease-out; will-change: transform; }
.tilt .tilt-inner { transition: transform .15s; }
.tilt-glow { position: absolute; inset: 0; border-radius: inherit; opacity: 0; transition: opacity .3s; pointer-events: none; background: radial-gradient(380px circle at var(--mx, 50%) var(--my, 50%), rgba(62, 245, 201, .16), transparent 60%); }
.tilt:hover .tilt-glow { opacity: 1; }

/* feature split */
.feature { display: grid; grid-template-columns: 1.1fr 1fr; gap: 56px; align-items: center; margin-bottom: 90px; }
.feat-text h3 { font-size: 1.6rem; font-weight: 700; margin: 0 0 16px; letter-spacing: -.02em; }
.feat-text p { color: var(--ink-dim); font-weight: 300; margin: 0 0 20px; }
.feat-list { list-style: none; margin: 0; padding: 0; }
.feat-list li { padding: 9px 0; color: var(--ink-dim); font-size: .95rem; display: flex; gap: 12px; align-items: flex-start; }
.feat-list li::before { content: ''; width: 18px; height: 18px; flex: none; margin-top: 2px; border-radius: 6px; background: var(--acc); box-shadow: 0 0 14px var(--glow); -webkit-mask: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24'%3E%3Cpath fill='black' d='M9 16.2L4.8 12l-1.4 1.4L9 19 21 7l-1.4-1.4z'/%3E%3C/svg%3E") center/contain no-repeat; mask: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24'%3E%3Cpath fill='black' d='M9 16.2L4.8 12l-1.4 1.4L9 19 21 7l-1.4-1.4z'/%3E%3C/svg%3E") center/contain no-repeat; }
.feat-visual { border: 1px solid var(--line); border-radius: 20px; padding: 30px; background: var(--bg-soft); min-height: 280px; position: relative; overflow: hidden; display: flex; align-items: center; }
.pipe { font-family: var(--mono); font-size: .82rem; color: var(--ink-dim); line-height: 2; }
.pipe .node { display: inline-block; border: 1px solid var(--line); border-radius: 8px; padding: 4px 10px; margin: 4px 0; color: var(--ink); }
.pipe .arrow { color: var(--acc); margin: 0 6px; }

/* compare table */
.cmp-wrap { overflow-x: auto; border-radius: 16px; -webkit-overflow-scrolling: touch; }
.cmp { width: 100%; min-width: 600px; border-collapse: collapse; border: 1px solid var(--line); border-radius: 16px; overflow: hidden; }
.cmp th, .cmp td { padding: 18px 22px; text-align: left; border-bottom: 1px solid var(--line); font-size: .95rem; }
.cmp th { font-family: var(--mono); font-size: .78rem; text-transform: uppercase; letter-spacing: .08em; color: var(--ink-dim); }
.cmp td:first-child { color: var(--ink-dim); font-weight: 300; }
.cmp .us { color: var(--acc); font-weight: 600; }
.cmp tr:last-child td { border-bottom: none; }
.cmp .us-col { background: rgba(62, 245, 201, .04); }

/* pricing */
.tiers { display: grid; grid-template-columns: repeat(3, 1fr); gap: 22px; align-items: stretch; }
.tier { border: 1px solid var(--line); border-radius: 20px; padding: 34px; background: var(--bg-soft); display: flex; flex-direction: column; }
.tier.hot { border-color: var(--acc); box-shadow: 0 0 60px -20px var(--glow); position: relative; }
.tier.hot::after { content: 'POPULAR'; position: absolute; top: -11px; right: 24px; font-family: var(--mono); font-size: .68rem; background: var(--acc); color: #04140f; padding: 4px 12px; border-radius: 999px; letter-spacing: .1em; }
.tier h3 { font-size: 1.2rem; font-weight: 600; margin: 0 0 8px; }
.tier .price { font-size: 2.2rem; font-weight: 800; margin: 12px 0; letter-spacing: -.03em; }
.tier .price small { font-size: .9rem; color: var(--ink-dim); font-weight: 300; }
.tier ul { list-style: none; margin: 20px 0 28px; padding: 0; flex: 1; }
.tier li { padding: 8px 0; color: var(--ink-dim); font-size: .92rem; border-bottom: 1px solid var(--line); }
.tier .btn { width: 100%; text-align: center; }

/* trust */
.trust { display: flex; gap: 14px; flex-wrap: wrap; justify-content: center; margin-top: 32px; }
.chip { font-family: var(--mono); font-size: .8rem; color: var(--ink-dim); border: 1px solid var(--line); border-radius: 999px; padding: 8px 16px; }
.chip b { color: var(--acc); }

/* faq */
.faq-list { display: grid; grid-template-columns: 1fr 1fr; gap: 18px; }
.faq-item { border: 1px solid var(--line); border-radius: 16px; padding: 24px; background: linear-gradient(180deg, rgba(255, 255, 255, .02), transparent); }
.faq-item h3 { font-size: 1.05rem; font-weight: 600; margin: 0 0 8px; }
.faq-item p { color: var(--ink-dim); font-size: .92rem; font-weight: 300; }

/* final cta */
.final { text-align: center; border: 1px solid var(--line); border-radius: 28px; padding: 72px 30px; background: radial-gradient(ellipse at 50% 0%, rgba(62, 245, 201, .1), transparent 60%), var(--bg-soft); margin: 60px 0; }
.final h2 { margin: 0 auto 18px; }

/* footer */
footer { position: relative; z-index: 2; border-top: 1px solid var(--line); padding: 40px 28px; text-align: center; color: var(--ink-dim); font-size: .85rem; }
.foot-links { display: flex; gap: 22px; justify-content: center; flex-wrap: wrap; margin-bottom: 14px; }
.foot-links a { color: var(--ink-dim); text-decoration: none; transition: color .2s; }
.foot-links a:hover { color: var(--acc); }
.foot-req { font-size: .8rem; color: var(--ink-dim); margin-bottom: 6px; }
.foot-req a { color: var(--acc); text-decoration: none; }
.disclaimer { max-width: 720px; margin: 18px auto 0; font-size: .78rem; color: #5a6378; font-weight: 300; }

/* scanner */
.cmp-hero { position: relative; border: 1px solid rgba(91, 140, 255, .22); border-radius: 28px; overflow: hidden; background: linear-gradient(160deg, rgba(91, 140, 255, .07), rgba(62, 245, 201, .03) 60%, transparent), var(--bg-soft); margin-top: 18px; }
.cmp-banner { display: flex; align-items: center; gap: 14px; padding: 18px 30px; border-bottom: 1px solid var(--line); background: rgba(255, 179, 71, .06); font-family: var(--mono); font-size: .82rem; color: var(--acc-warm); }
.cmp-banner b { color: var(--ink); }
.scanner { display: grid; grid-template-columns: 1fr 1.15fr; gap: 0; }
.scan-input { padding: 30px; border-right: 1px solid var(--line); }
.scan-label { font-family: var(--mono); font-size: .74rem; color: var(--ink-dim); text-transform: uppercase; letter-spacing: .1em; margin-bottom: 12px; display: block; }
.scan-text { width: 100%; min-height: 240px; background: var(--bg); border: 1px solid var(--line); border-radius: 14px; padding: 18px; color: var(--ink); font-family: var(--mono); font-size: .84rem; line-height: 1.7; resize: vertical; outline: none; }
.scan-text:focus { border-color: var(--acc-2); }
.scan-run { margin-top: 16px; width: 100%; display: flex; align-items: center; justify-content: center; gap: 10px; }
.scan-out { padding: 30px; min-height: 300px; position: relative; }
:deep(.scan-placeholder) { color: var(--ink-dim); font-family: var(--mono); font-size: .86rem; text-align: center; padding-top: 90px; font-weight: 300; }
:deep(.risk-badge) { display: inline-flex; align-items: center; gap: 10px; font-family: var(--mono); font-size: .82rem; font-weight: 700; padding: 9px 16px; border-radius: 999px; text-transform: uppercase; letter-spacing: .08em; margin-bottom: 8px; }
:deep(.risk-critical) { background: rgba(255, 71, 87, .12); color: #ff6b7a; border: 1px solid rgba(255, 71, 87, .35); }
:deep(.scan-summary) { color: var(--ink-dim); font-size: .9rem; font-weight: 300; margin: 10px 0 22px; }
:deep(.viol) { border: 1px solid var(--line); border-left: 3px solid #ff6b7a; border-radius: 10px; padding: 16px 18px; margin-bottom: 12px; background: rgba(255, 71, 87, .03); opacity: 0; transform: translateX(12px); animation: slideIn .4s forwards; }
@keyframes slideIn { to { opacity: 1; transform: none; } }
:deep(.viol-head) { display: flex; align-items: center; gap: 10px; font-weight: 600; font-size: .95rem; margin-bottom: 8px; }
:deep(.viol-tag) { font-family: var(--mono); font-size: .66rem; background: #ff6b7a; color: #1a0408; padding: 3px 8px; border-radius: 6px; letter-spacing: .06em; }
:deep(.viol-quote) { font-size: .86rem; color: var(--ink-dim); font-style: italic; border-left: 2px solid var(--line); padding-left: 12px; margin-bottom: 10px; }
:deep(.viol-norms) { display: flex; gap: 6px; flex-wrap: wrap; }
:deep(.norm) { font-family: var(--mono); font-size: .72rem; color: var(--acc); border: 1px solid rgba(62, 245, 201, .3); border-radius: 7px; padding: 3px 9px; background: rgba(62, 245, 201, .06); }
:deep(.scan-meta) { display: flex; gap: 20px; margin-top: 18px; padding-top: 16px; border-top: 1px solid var(--line); font-family: var(--mono); font-size: .74rem; color: var(--ink-dim); }
:deep(.scan-meta b) { color: var(--acc); font-size: 1.1rem; display: block; }

.svg-ic { width: 26px; height: 26px; display: block; stroke: var(--acc); stroke-width: 1.6; fill: none; stroke-linecap: round; stroke-linejoin: round; }

/* reveal */
.reveal { opacity: 0; transform: translateY(28px); transition: opacity .7s, transform .7s; }
.reveal.in { opacity: 1; transform: none; }

.lb-landing a:focus-visible,
.lb-landing button:focus-visible,
.lb-landing textarea:focus-visible { outline: 3px solid var(--acc-2); outline-offset: 3px; border-radius: 8px; }

@media (max-width: 760px) {
  .scanner { grid-template-columns: 1fr; }
  .scan-input { border-right: none; border-bottom: 1px solid var(--line); }
}
@media (max-width: 860px) {
  .nav-links a { display: none; }
  .stats { grid-template-columns: repeat(2, 1fr); gap: 32px; }
  .cards, .tiers, .faq-list { grid-template-columns: 1fr; }
  .feature { grid-template-columns: 1fr; gap: 28px; }
  .cmp th, .cmp td { padding: 13px 14px; font-size: .9rem; }
}
@media (prefers-reduced-motion: reduce) {
  .lb-landing *, .lb-landing *::before, .lb-landing *::after {
    animation-duration: .001ms !important; animation-iteration-count: 1 !important;
    transition-duration: .001ms !important; scroll-behavior: auto !important;
  }
  .reveal { opacity: 1; transform: none; }
  #lb-webgl { display: none; }
  .tilt { transform: none !important; }
}
</style>
