#!/usr/bin/env python3
"""Baseline-прогон точности анализа рекламы на golden set.

Прогоняет каждый материал через rag POST /analyze (внутри контейнера),
сравнивает риски системы с экспертной разметкой (golden_set.json):
  - recall: сколько ожидаемых нарушений система нашла
  - known-FP: сколько ложноположительных эксперта система воспроизводит
  - unclassified: риски системы, не попавшие ни в expected, ни в known-FP
    (требуют ручного взгляда — потенциально новые FP или верные находки)

Запуск (с хоста, стек поднят):
    python3 rag/scripts/eval/run_baseline.py
Требует запущенный контейнер legalbot_ai-rag-1.
"""
from __future__ import annotations

import json
import subprocess
import sys
import time
from pathlib import Path

EVAL_DIR = Path(__file__).resolve().parent
RAG_CONTAINER = "legalbot_ai-rag-1"
# Пауза между материалами — free-tier Yandex ~1 RPS, без неё ловим 429.
MATERIAL_PAUSE_SEC = 8


def analyze_via_container(text: str) -> dict:
    """POST текст материала в rag /analyze внутри контейнера, вернуть JSON."""
    # Кладём текст во временный файл в контейнере и шлём как form-поле text.
    subprocess.run(
        ["docker", "exec", "-i", RAG_CONTAINER, "sh", "-c", "cat > /tmp/_m.txt"],
        input=text.encode("utf-8"), check=True,
    )
    out = subprocess.run(
        ["docker", "exec", RAG_CONTAINER, "curl", "-s", "-X", "POST",
         "http://localhost:8000/analyze", "-F", "text=</tmp/_m.txt",
         "-F", "top_k=10"],
        capture_output=True, check=True,
    )
    raw = out.stdout.decode("utf-8", errors="replace")
    try:
        return json.loads(raw)
    except json.JSONDecodeError:
        print(f"  ! не удалось распарсить ответ /analyze: {raw[:300]}", file=sys.stderr)
        return {"risks": [], "summary": "", "overall_risk_level": "error"}


def risk_blob(risk: dict) -> str:
    parts = [
        str(risk.get("law_reference", "")),
        str(risk.get("fragment", "")),
        str(risk.get("description", "")),
        str(risk.get("suggestion", "")),
    ]
    return " ".join(parts).lower()


def any_kw(blob: str, keywords: list[str]) -> bool:
    return any(kw.lower() in blob for kw in keywords)


def main() -> None:
    # argv[1] — имя файла golden set (по умолч. golden_set.json),
    # argv[2] — имя файла отчёта (по умолч. baseline_report.md).
    set_name = sys.argv[1] if len(sys.argv) > 1 else "golden_set.json"
    out_name = sys.argv[2] if len(sys.argv) > 2 else "baseline_report.md"
    gs = json.loads((EVAL_DIR / set_name).read_text(encoding="utf-8"))
    materials = gs["materials"]

    agg_expected = agg_found = agg_known_fp = agg_known_fp_repro = 0
    agg_sys_risks = agg_unclassified = 0
    report_lines: list[str] = ["# Baseline точности — отчёт\n"]
    # Сайдкар: полные ответы /analyze по каждому материалу — чтобы потом можно
    # было прогонять LLM-judge многократно (разные судьи, кросс-bias) БЕЗ
    # повторного дорогого вызова analyze.
    sidecar: dict[str, dict] = {}

    for idx, m in enumerate(materials):
        if idx:
            time.sleep(MATERIAL_PAUSE_SEC)  # щадим free-tier rate limit
        text = (EVAL_DIR / m["file"]).read_text(encoding="utf-8")
        print(f"→ analyze: {m['id']} ({m['title']})")
        resp = analyze_via_container(text)
        risks = resp.get("risks", []) or []
        blobs = [risk_blob(r) for r in risks]
        sidecar[m["id"]] = resp

        report_lines.append(f"\n## {m['id']} — {m['title']}")
        report_lines.append(f"Система ранее (эксперт): {m.get('system_gave','')}")
        report_lines.append(f"Система сейчас: {len(risks)} рисков, оценка={resp.get('overall_risk_level')}")

        # recall по ожидаемым нарушениям
        found, missed = [], []
        for ev in m["expected_violations"]:
            hit = any(any_kw(b, ev["match_keywords"]) for b in blobs)
            (found if hit else missed).append(ev)
        agg_expected += len(m["expected_violations"])
        agg_found += len(found)
        report_lines.append(f"\n**Ожидаемые нарушения: {len(found)}/{len(m['expected_violations'])} найдено**")
        for ev in found:
            report_lines.append(f"  - ✅ НАЙДЕНО: {ev['summary']}")
        for ev in missed:
            report_lines.append(f"  - ❌ ПРОПУЩЕНО (FN): {ev['summary']}")

        # воспроизведение known-FP эксперта
        agg_known_fp += len(m["false_positives"])
        repro_fp_blobs = set()
        for fp in m["false_positives"]:
            matching = [i for i, b in enumerate(blobs) if any_kw(b, fp["match_keywords"])]
            if matching:
                agg_known_fp_repro += 1
                repro_fp_blobs.update(matching)
                report_lines.append(f"  - 🔴 ЛОЖНОПОЛОЖИТ. (воспроизв.): {fp['summary']}")

        # риски системы, не отнесённые ни к expected, ни к known-FP
        exp_kw = [kw for ev in m["expected_violations"] for kw in ev["match_keywords"]]
        unclassified = []
        for i, b in enumerate(blobs):
            in_expected = any_kw(b, exp_kw)
            in_fp = i in repro_fp_blobs
            if not in_expected and not in_fp:
                unclassified.append(risks[i])
        agg_sys_risks += len(risks)
        agg_unclassified += len(unclassified)
        if unclassified:
            report_lines.append(f"\n  Прочие риски системы ({len(unclassified)}) — на ручной разбор:")
            for r in unclassified:
                report_lines.append(f"    · [{r.get('risk_level')}] {r.get('law_reference')}: {str(r.get('description',''))[:120]}")

    # ─── агрегат ───
    recall = agg_found / agg_expected if agg_expected else 0.0
    fp_repro_rate = agg_known_fp_repro / agg_known_fp if agg_known_fp else 0.0
    report_lines.insert(1, (
        f"\n## Итог\n"
        f"- Материалов: {len(materials)}\n"
        f"- Recall по экспертным нарушениям: **{agg_found}/{agg_expected} = {recall:.0%}**\n"
        f"- Воспроизведено ложноположительных эксперта: **{agg_known_fp_repro}/{agg_known_fp} = {fp_repro_rate:.0%}**\n"
        f"- Всего рисков выдано системой: {agg_sys_risks}\n"
        f"- Из них не классифицировано (ручной разбор): {agg_unclassified}\n"
    ))

    out = EVAL_DIR / out_name
    out.write_text("\n".join(report_lines), encoding="utf-8")
    sidecar_path = out.with_suffix(".json")
    sidecar_path.write_text(json.dumps(sidecar, ensure_ascii=False, indent=2), encoding="utf-8")
    print("\n" + "\n".join(report_lines[:12]))
    print(f"\nПолный отчёт: {out}")
    print(f"JSON-сайдкар:  {sidecar_path}")


if __name__ == "__main__":
    main()
