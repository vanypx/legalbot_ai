"""H3b — анализ результатов нагрузочного теста.

Читает runs.jsonl, группирует по concurrency, считает:
  - success_rate с Wilson 95% CI,
  - error_rate с Wilson 95% CI,
  - p50, p95, p99 (success only),
  - bootstrap 95% CI на p95,
  - throughput (успешных анализов в секунду) — оценочно по среднему wall_time.

Сохраняет report.json и report.md + графики:
  - chart_latency_vs_concurrency.png,
  - chart_error_rate_vs_concurrency.png.
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402

ROOT = Path(__file__).parent
REPORTS_DIR = ROOT / "reports"

# импорт stats.py из rag/scripts/eval
RAG_EVAL = ROOT.parent.parent / "eval"
sys.path.insert(0, str(RAG_EVAL))
from stats import wilson_ci, bootstrap_pct_ci, fmt_ci  # noqa: E402


def load_runs(path: Path) -> list[dict]:
    rows = []
    with path.open(encoding="utf-8") as fp:
        for line in fp:
            line = line.strip()
            if line:
                rows.append(json.loads(line))
    return rows


def group_by_concurrency(rows: list[dict]) -> dict[int, list[dict]]:
    groups: dict[int, list[dict]] = {}
    for r in rows:
        groups.setdefault(r["concurrency"], []).append(r)
    return dict(sorted(groups.items()))


def summarize(rows: list[dict]) -> dict:
    n = len(rows)
    success = [r for r in rows if r["error_code"] is None]
    s = len(success)
    error_breakdown: dict[str, int] = {}
    for r in rows:
        if r["error_code"]:
            key = r["error_code"].split(":")[0]
            error_breakdown[key] = error_breakdown.get(key, 0) + 1

    success_ms = sorted([r["total_ms"] for r in success])

    def pct(arr, q):
        if not arr:
            return None
        idx = min(int(round(len(arr) * q)) - 1, len(arr) - 1)
        return arr[max(idx, 0)]

    p50 = pct(success_ms, 0.50)
    p95 = pct(success_ms, 0.95)
    p99 = pct(success_ms, 0.99)

    success_rate_ci = wilson_ci(s, n) if n else (None, None)
    error_rate_ci = wilson_ci(n - s, n) if n else (None, None)
    # Bootstrap CI на p95 (если хотя бы 5 успешных)
    # stats.bootstrap_pct_ci ожидает percentile в процентах (95, не 0.95)
    p95_ci = None
    if len(success_ms) >= 5:
        p95_ci = bootstrap_pct_ci(success_ms, 95.0, n_boot=1000, alpha=0.05, seed=42)

    return {
        "n_total": n,
        "n_success": s,
        "success_rate": s / n if n else None,
        "success_rate_ci_low": success_rate_ci[0],
        "success_rate_ci_high": success_rate_ci[1],
        "error_rate": (n - s) / n if n else None,
        "error_rate_ci_low": error_rate_ci[0],
        "error_rate_ci_high": error_rate_ci[1],
        "error_breakdown": error_breakdown,
        "p50_ms": p50,
        "p95_ms": p95,
        "p99_ms": p99,
        "p95_ci_low": p95_ci[0] if p95_ci else None,
        "p95_ci_high": p95_ci[1] if p95_ci else None,
        "min_ms": success_ms[0] if success_ms else None,
        "max_ms": success_ms[-1] if success_ms else None,
        "ttfr_p95_ms": pct(sorted([r["ttfr_ms"] for r in success if r.get("ttfr_ms")]), 0.95),
    }


def render_report_md(by_c: dict[int, dict], runs_path: Path) -> str:
    lines = [
        "# H3b — concurrency load test: результаты",
        "",
        f"Источник: `{runs_path.relative_to(ROOT)}`",
        "",
        "## Сводка по concurrency",
        "",
        "| c | n | success | error_rate (95% CI) | p50 | p95 (95% bootstrap CI) | p99 | error breakdown |",
        "|---|---|---|---|---|---|---|---|",
    ]
    for c, s in by_c.items():
        er = (s["error_rate"] or 0) * 100
        er_lo = (s["error_rate_ci_low"] or 0) * 100
        er_hi = (s["error_rate_ci_high"] or 0) * 100
        p50 = (s["p50_ms"] or 0) / 1000
        p95 = (s["p95_ms"] or 0) / 1000
        p95_ci_lo = (s["p95_ci_low"] or 0) / 1000 if s["p95_ci_low"] else None
        p95_ci_hi = (s["p95_ci_high"] or 0) / 1000 if s["p95_ci_high"] else None
        p99 = (s["p99_ms"] or 0) / 1000
        p95_str = (
            f"{p95:.1f}s ({p95_ci_lo:.1f}–{p95_ci_hi:.1f}s)"
            if p95_ci_lo is not None
            else f"{p95:.1f}s"
        )
        eb = ", ".join(f"{k}:{v}" for k, v in s["error_breakdown"].items()) if s["error_breakdown"] else "—"
        lines.append(
            f"| {c} | {s['n_total']} | {s['n_success']}/{s['n_total']} | "
            f"{er:.1f}% [{er_lo:.1f}; {er_hi:.1f}]% | {p50:.1f}s | {p95_str} | {p99:.1f}s | {eb} |"
        )

    lines.append("")
    lines.append("## Условие отвержения H₀ для H3b")
    lines.append("")
    lines.append("Проверяется покомпонентно для каждой concurrency-точки:")
    lines.append("- c ∈ {1, 2, 5}: верх. граница bootstrap-CI на p95 ≤ 60 000 мс И error_rate ≤ 2%")
    lines.append("- c = 10: p95 ≤ 90 000 мс И error_rate ≤ 10%")
    lines.append("- c = 20: knee point — допускается error_rate > 50%, фиксируется как граница")
    return "\n".join(lines)


def plot_latency(by_c: dict[int, dict], out_path: Path) -> None:
    cs = list(by_c.keys())
    p50s = [(by_c[c]["p50_ms"] or 0) / 1000 for c in cs]
    p95s = [(by_c[c]["p95_ms"] or 0) / 1000 for c in cs]
    p99s = [(by_c[c]["p99_ms"] or 0) / 1000 for c in cs]
    p95_low = [(by_c[c]["p95_ci_low"] or 0) / 1000 if by_c[c]["p95_ci_low"] else None for c in cs]
    p95_high = [(by_c[c]["p95_ci_high"] or 0) / 1000 if by_c[c]["p95_ci_high"] else None for c in cs]

    fig, ax = plt.subplots(figsize=(8, 5))
    ax.plot(cs, p50s, "o-", label="p50", color="#2c7fb8")
    ax.plot(cs, p95s, "s-", label="p95", color="#d95f0e")
    ax.plot(cs, p99s, "^-", label="p99", color="#8856a7")
    # Bootstrap CI на p95 — заливка
    if all(v is not None for v in p95_low) and all(v is not None for v in p95_high):
        ax.fill_between(cs, p95_low, p95_high, alpha=0.18, color="#d95f0e", label="p95 95% bootstrap CI")
    ax.axhline(60, color="gray", linestyle="--", linewidth=0.7, label="SLO p95 ≤ 60s")
    ax.set_xlabel("concurrency")
    ax.set_ylabel("latency, секунды")
    ax.set_title("H3b: end-to-end latency vs concurrency")
    ax.set_xticks(cs)
    ax.legend()
    ax.grid(alpha=0.3)
    fig.tight_layout()
    fig.savefig(out_path, dpi=120)
    plt.close(fig)


def plot_error_rate(by_c: dict[int, dict], out_path: Path) -> None:
    cs = list(by_c.keys())
    ers = [(by_c[c]["error_rate"] or 0) * 100 for c in cs]
    ers_lo = [(by_c[c]["error_rate_ci_low"] or 0) * 100 for c in cs]
    ers_hi = [(by_c[c]["error_rate_ci_high"] or 0) * 100 for c in cs]

    fig, ax = plt.subplots(figsize=(8, 5))
    ax.bar(cs, ers, width=0.6, color="#fc8d59", alpha=0.8, label="error_rate, %")
    for i, c in enumerate(cs):
        ax.plot([c, c], [ers_lo[i], ers_hi[i]], color="black", linewidth=1.2)
    ax.axhline(2, color="green", linestyle="--", linewidth=0.7, label="2% threshold (c≤5)")
    ax.axhline(10, color="orange", linestyle="--", linewidth=0.7, label="10% threshold (c=10)")
    ax.axhline(50, color="red", linestyle="--", linewidth=0.7, label="knee point 50%")
    ax.set_xlabel("concurrency")
    ax.set_ylabel("error_rate, %")
    ax.set_title("H3b: error_rate с Wilson 95% CI vs concurrency")
    ax.set_xticks(cs)
    ax.legend()
    ax.grid(alpha=0.3)
    fig.tight_layout()
    fig.savefig(out_path, dpi=120)
    plt.close(fig)


def main() -> None:
    import argparse
    parser = argparse.ArgumentParser()
    parser.add_argument("--input", default=str(REPORTS_DIR / "runs.jsonl"))
    parser.add_argument("--mode", default="full", help="Префикс для report (pilot/full)")
    args = parser.parse_args()

    runs_path = Path(args.input)
    if not runs_path.exists():
        sys.exit(f"Нет файла {runs_path} — сначала запусти load_test.py")

    rows = load_runs(runs_path)
    if not rows:
        sys.exit("В лог-файле нет записей")

    groups = group_by_concurrency(rows)
    by_c = {c: summarize(rs) for c, rs in groups.items()}

    # Текстовый и markdown отчёты
    report_json = {"by_concurrency": by_c}
    json_path = REPORTS_DIR / f"score_{args.mode}.json"
    json_path.write_text(json.dumps(report_json, ensure_ascii=False, indent=2, default=str), encoding="utf-8")

    md = render_report_md(by_c, runs_path)
    md_path = REPORTS_DIR / f"score_{args.mode}.md"
    md_path.write_text(md, encoding="utf-8")

    # Графики
    plot_latency(by_c, REPORTS_DIR / f"chart_latency_{args.mode}.png")
    plot_error_rate(by_c, REPORTS_DIR / f"chart_error_rate_{args.mode}.png")

    # Печать в консоль
    print(f"\n=== H3b score ({args.mode}) ===\n")
    for c, s in by_c.items():
        p95s = (s['p95_ms'] or 0) / 1000
        p95_lo = (s['p95_ci_low'] or 0) / 1000 if s['p95_ci_low'] else None
        p95_hi = (s['p95_ci_high'] or 0) / 1000 if s['p95_ci_high'] else None
        ci_str = f" CI [{p95_lo:.1f}; {p95_hi:.1f}]s" if p95_lo is not None else ""
        eb_str = ", ".join(f"{k}:{v}" for k, v in s["error_breakdown"].items()) or "—"
        print(
            f"  c={c:<3} n={s['n_total']} success={s['n_success']} "
            f"err={(s['error_rate'] or 0) * 100:5.1f}% "
            f"p50={(s['p50_ms'] or 0)/1000:5.1f}s "
            f"p95={p95s:5.1f}s{ci_str} "
            f"errors=[{eb_str}]"
        )
    print(f"\nReports: {json_path}, {md_path}")


if __name__ == "__main__":
    main()
