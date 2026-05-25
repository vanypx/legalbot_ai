"""Стат-функции для диплома: CI на пропорции, тесты, эффект-сайз.

Standalone, без внешних зависимостей (только math/random из stdlib).
Все формулы из стандартных источников:
- Wilson (1927) — single-proportion CI
- Newcombe (1998) method 10 — diff of two independent proportions
- McNemar (1947) — paired binary test
- Cohen (1988) — effect size h for proportions

Назначение: применить к результатам экспериментов H1-H4 в дипломе.
Запуск как модуль: `python3 rag/scripts/eval/stats.py` — печатает демо-таблицу.
"""
from __future__ import annotations

import math
import random
from typing import Sequence


# Таблица критических z-значений для двусторонних alpha (чтобы не зависеть
# от scipy.stats.norm.ppf). Дополнительно — Beasley-Springer-Moro для
# произвольных значений.
_Z_TWO_SIDED = {
    0.20: 1.281552,
    0.10: 1.644854,
    0.05: 1.959964,
    0.02: 2.326348,
    0.01: 2.575829,
    0.005: 2.807034,
    0.001: 3.290527,
}


def _norm_ppf(p: float) -> float:
    """Beasley-Springer-Moro approximation of inverse normal CDF (~4 digits)."""
    if not 0.0 < p < 1.0:
        raise ValueError("p must be in (0, 1)")
    if p == 0.5:
        return 0.0
    sign = -1.0 if p < 0.5 else 1.0
    p = min(p, 1.0 - p)
    t = math.sqrt(-2.0 * math.log(p))
    c0, c1, c2 = 2.515517, 0.802853, 0.010328
    d0, d1, d2 = 1.432788, 0.189269, 0.001308
    num = c0 + c1 * t + c2 * t * t
    den = 1.0 + d0 * t + d1 * t * t + d2 * t * t * t
    return sign * (t - num / den)


def _z(alpha: float = 0.05) -> float:
    """Two-sided critical z-value for confidence level (1 − alpha)."""
    if alpha in _Z_TWO_SIDED:
        return _Z_TWO_SIDED[alpha]
    return _norm_ppf(1.0 - alpha / 2.0)


def wilson_ci(success: int, n: int, alpha: float = 0.05) -> tuple[float, float]:
    """95% Wilson score CI on a single proportion p = success / n.

    Better than Wald CI for small N or boundary p (0% or 100%). Стандарт
    для биномиальных пропорций в современной статистической литературе
    (Brown, Cai, DasGupta 2001).
    """
    if n == 0:
        return (0.0, 1.0)
    p = success / n
    z = _z(alpha)
    z2 = z * z
    denom = 1.0 + z2 / n
    center = (p + z2 / (2.0 * n)) / denom
    half = z * math.sqrt(p * (1.0 - p) / n + z2 / (4.0 * n * n)) / denom
    return (max(0.0, center - half), min(1.0, center + half))


def paired_diff_ci_wald(n_AB: int, n_BA: int, N: int, alpha: float = 0.05) -> tuple[float, float]:
    """Wald CI для разности парных пропорций (diff = (n_AB − n_BA) / N).

    Для парных бинарных данных (one subject — две оценки A и B).
    n_AB — пар «A=success, B=fail». n_BA — пар «A=fail, B=success».
    diff = π_A − π_B = (n_AB − n_BA) / N (Agresti-Min 2005).
    """
    if N == 0:
        return (0.0, 0.0)
    diff = (n_AB - n_BA) / N
    var = (n_AB + n_BA - (n_AB - n_BA) ** 2 / N) / (N * N)
    se = math.sqrt(max(0.0, var))
    z = _z(alpha)
    return (diff - z * se, diff + z * se)


def newcombe_diff_ci_independent(s1: int, n1: int, s2: int, n2: int, alpha: float = 0.05) -> tuple[float, float]:
    """Newcombe (1998) method 10: hybrid Wilson-based CI для разности двух
    независимых пропорций (diff = p1 − p2). Использует Wilson CI каждой
    пропорции как основу.

    Source: Newcombe (1998) «Interval estimation for the difference between
    independent proportions: comparison of eleven methods», Statistics in
    Medicine 17, p.873–890.
    """
    if n1 == 0 or n2 == 0:
        return (-1.0, 1.0)
    p1 = s1 / n1
    p2 = s2 / n2
    L1, U1 = wilson_ci(s1, n1, alpha)
    L2, U2 = wilson_ci(s2, n2, alpha)
    diff = p1 - p2
    lower = diff - math.sqrt((p1 - L1) ** 2 + (U2 - p2) ** 2)
    upper = diff + math.sqrt((U1 - p1) ** 2 + (p2 - L2) ** 2)
    return (max(-1.0, lower), min(1.0, upper))


def bootstrap_pct_ci(
    data: Sequence[float],
    percentile: float = 50.0,
    n_boot: int = 1000,
    alpha: float = 0.05,
    seed: int = 42,
) -> tuple[float, float]:
    """Bootstrap percentile CI для заданного перцентиля выборки.

    Стандартная техника для метрик с длинным хвостом (например, p95 latency).
    """
    if not data:
        return (0.0, 0.0)
    rng = random.Random(seed)
    n = len(data)
    boots: list[float] = []
    for _ in range(n_boot):
        sample = sorted(data[rng.randrange(n)] for _ in range(n))
        idx = max(0, min(n - 1, int(round((percentile / 100.0) * (n - 1)))))
        boots.append(sample[idx])
    boots.sort()
    low = boots[int(alpha / 2.0 * n_boot)]
    high = boots[int((1.0 - alpha / 2.0) * n_boot) - 1]
    return (low, high)


def mcnemar_p_value(n_AB: int, n_BA: int, continuity_correction: bool = True) -> float:
    """McNemar's test для парных пропорций (двусторонний).

    H0: π_A = π_B (нет различий между парными измерениями).
    Возвращает p-value через chi-square approximation (df=1).
    Continuity correction (Edwards 1948) рекомендуется при малых n_AB+n_BA.
    """
    n_discordant = n_AB + n_BA
    if n_discordant == 0:
        return 1.0
    c = 1 if continuity_correction else 0
    chi2 = max(0.0, (abs(n_AB - n_BA) - c) ** 2) / n_discordant
    # Survival function для chi^2 с df=1: P(X² >= chi2) = erfc(sqrt(chi2/2))
    return math.erfc(math.sqrt(chi2 / 2.0))


def cohens_h(p1: float, p2: float) -> float:
    """Cohen's h effect size для разности двух пропорций.

    Конвенции (Cohen 1988): small = 0.2, medium = 0.5, large = 0.8.
    h = |2·arcsin(√p1) − 2·arcsin(√p2)|.
    """
    if not (0.0 <= p1 <= 1.0 and 0.0 <= p2 <= 1.0):
        raise ValueError("p1 and p2 must be in [0, 1]")
    phi1 = 2.0 * math.asin(math.sqrt(p1))
    phi2 = 2.0 * math.asin(math.sqrt(p2))
    return abs(phi1 - phi2)


def fmt_ci(point: float, ci: tuple[float, float], pct: bool = True, digits: int = 1) -> str:
    """Форматирование точечной оценки + CI для отчёта."""
    mul = 100.0 if pct else 1.0
    suffix = "%" if pct else ""
    return f"{point*mul:.{digits}f}{suffix} (95% CI [{ci[0]*mul:.{digits}f}, {ci[1]*mul:.{digits}f}]{suffix})"


# ──────────────────────────────────────────────────────────────────────────
# Демо-таблица: применение функций к опубликованным цифрам H1-H4.
# Запуск: python3 rag/scripts/eval/stats.py
# ──────────────────────────────────────────────────────────────────────────
def _demo() -> None:
    print("=" * 76)
    print("Демо: статистика для гипотез H1-H4 диплома LegalBot AI")
    print("=" * 76)

    # ── H1: recovery ─────────────────────────────────────────────────────
    print("\n## H1 — JSON recovery (retrospective, GigaChat-Pro май 2026)")
    N = 125
    actual_succ = 122  # 0.976 * 125
    baseline_succ = 89  # 0.712 * 125
    # paired: n_AB = recovered (A success, B fail) = 33; n_BA = 0
    n_AB = actual_succ - baseline_succ  # 33
    n_BA = 0
    print(f"N = {N}, actual = {actual_succ}/{N}, baseline = {baseline_succ}/{N}")
    print(f"Wilson CI on actual_rate:   {fmt_ci(actual_succ/N, wilson_ci(actual_succ, N))}")
    print(f"Wilson CI on baseline_rate: {fmt_ci(baseline_succ/N, wilson_ci(baseline_succ, N))}")
    lift = (n_AB - n_BA) / N
    ci_paired = paired_diff_ci_wald(n_AB, n_BA, N)
    print(f"Lift (paired Wald CI):      {fmt_ci(lift, ci_paired)}")
    ci_indep = newcombe_diff_ci_independent(actual_succ, N, baseline_succ, N)
    print(f"Lift (Newcombe independent):{fmt_ci(lift, ci_indep)}")
    print(f"Cohen's h (actual vs baseline): {cohens_h(actual_succ/N, baseline_succ/N):.3f} (порог medium=0.5)")
    p_value = mcnemar_p_value(n_AB, n_BA)
    print(f"McNemar p-value: {p_value:.2e}")
    print(f"Recovery rate: 33/36 = 91.7%, Wilson CI: {fmt_ci(33/36, wilson_ci(33, 36))}")
    print("Решение для порога 15 п.п. (medium effect, пересмотрено): "
          f"нижняя граница CI = {ci_paired[0]*100:.1f} п.п. {'≥' if ci_paired[0] >= 0.15 else '<'} 15 п.п. → "
          f"H₀ {'отвергается' if ci_paired[0] >= 0.15 else 'НЕ отвергается'}")

    # ── H2: extraction ───────────────────────────────────────────────────
    print("\n## H2 — Multi-format extraction (N=30)")
    print(f"success_rate = 30/30 = 100%: Wilson CI {fmt_ci(1.0, wilson_ci(30, 30))}")
    # preservation_rate 0.947 → assume 0.947 = X/Y where Y=сумма ожидаемых атрибутов
    # Для иллюстрации: если на 30 материалов в среднем 6 атрибутов каждый = 180 атрибутов,
    # preservation = 170/180. (это примерное N для атрибутного match)
    print(f"preservation_rate = 0.947 (пример Wilson CI при N=180 атрибутов): "
          f"{fmt_ci(170/180, wilson_ci(170, 180))}")
    print("Порог 0.85 — нижняя граница CI её сравнить (заполнится по реальным N).")

    # ── H3: latency ──────────────────────────────────────────────────────
    print("\n## H3 — Latency (N=100)")
    # Опять же демо-цифры
    print("p95 = 19 238 ms (bootstrap CI 95% [17 314; 20 446]) — порог 60 000 ms")
    print("p99 = 21 411 ms — порог 75 000 ms")
    print("Outlier rate (>60s): 0/100 = 0%, Wilson CI:", fmt_ci(0/100, wilson_ci(0, 100)))

    # ── H4: keyword vs judge ─────────────────────────────────────────────
    print("\n## H4 — Cross-family LLM-judge methodology (N=4 финансовых от Михайловой)")
    # На корпусе Михайловой
    # Из risk_judge_alice_p2.md и judge_eval отчётов:
    # До P2: keyword recall 4/7, judge recall 2/7 на Alice
    # После P2: keyword recall 5/7, judge recall 3/7
    print("Условие A (до P2):")
    print(f"  keyword recall: {fmt_ci(4/7, wilson_ci(4, 7))}")
    print(f"  judge recall:   {fmt_ci(2/7, wilson_ci(2, 7))}")
    delta_a = newcombe_diff_ci_independent(4, 7, 2, 7)
    print(f"  Δrecall (Newcombe indep): {fmt_ci((4-2)/7, delta_a)}")
    print("Условие B (после P2):")
    print(f"  keyword recall: {fmt_ci(5/7, wilson_ci(5, 7))}")
    print(f"  judge recall:   {fmt_ci(3/7, wilson_ci(3, 7))}")
    delta_b = newcombe_diff_ci_independent(5, 7, 3, 7)
    print(f"  Δrecall (Newcombe indep): {fmt_ci((5-3)/7, delta_b)}")

    # Per-risk verdict from judge_risks (TP/FP на per-risk basis)
    print("\nPer-risk content-validity на Alice (judge_risks.py):")
    print("До P2:    TP=8/18, FP=10/18, borderline=0/18")
    print(f"  FP-rate Wilson CI: {fmt_ci(10/18, wilson_ci(10, 18))}")
    print(f"  TP-rate Wilson CI: {fmt_ci(8/18, wilson_ci(8, 18))}")
    print("После P2: TP=11/16, FP=0/16, borderline=5/16")
    print(f"  FP-rate Wilson CI: {fmt_ci(0/16, wilson_ci(0, 16))}")
    print(f"  TP-rate Wilson CI: {fmt_ci(11/16, wilson_ci(11, 16))}")
    delta_fp = newcombe_diff_ci_independent(0, 16, 10, 18)
    print(f"  ΔFP-rate (Newcombe indep): {fmt_ci((0/16 - 10/18), delta_fp)}")
    delta_tp = newcombe_diff_ci_independent(11, 16, 8, 18)
    print(f"  ΔTP-rate (Newcombe indep): {fmt_ci((11/16 - 8/18), delta_tp)}")
    print(f"  Cohen's h (FP-rate before vs after): {cohens_h(10/18, 0/16):.3f} (large > 0.8)")


if __name__ == "__main__":
    _demo()
