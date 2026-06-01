#!/usr/bin/env python3
"""H4 benchmark scorer — anchored scoring (см. H4_benchmark_preregistration.md).

Прогоняет каждую benchmark-статью через /analyze, считает:
  - recall  = detected_violations / all_inserted_violations  (+ Wilson CI)
  - specificity = clean_distractors_not_flagged / all_distractors (+ Wilson CI)
  - разбивка recall по length_tier (length-sensitivity)

Detected (TP): среди рисков системы есть такой, чей fragment/description пересекает
вставленную фразу (двунаправленное словесное перекрытие ≥ THRESHOLD) — НЕЗАВИСИМО от
процитированной статьи. Точность цитаты статьи считается отдельной метрикой
(citation-accuracy) и в recall не входит. FP: риск пересекает чистый дистрактор.

Скоринг привязан к ИЗВЕСТНЫМ вставкам — не к свободному подбору ключевых слов.

Запуск (стек поднят):
    python3 rag/scripts/eval/run_benchmark.py golden_set_benchmark_holdout.json benchmark_holdout_run1.md
"""
from __future__ import annotations

import json
import re
import subprocess
import sys
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from stats import wilson_ci, fmt_ci  # noqa: E402

EVAL_DIR = Path(__file__).resolve().parent
RAG_CONTAINER = "legalbot_ai-rag-1"
MATERIAL_PAUSE_SEC = 8
WORD_OVERLAP_THRESHOLD = 0.60  # доля слов вставленной фразы, найденных во фрагменте риска


def analyze_via_container(text: str) -> dict:
    subprocess.run(
        ["docker", "exec", "-i", RAG_CONTAINER, "sh", "-c", "cat > /tmp/_m.txt"],
        input=text.encode("utf-8"), check=True,
    )
    out = subprocess.run(
        ["docker", "exec", RAG_CONTAINER, "curl", "-s", "-X", "POST",
         "http://localhost:8000/analyze", "-F", "text=</tmp/_m.txt", "-F", "top_k=10"],
        capture_output=True, check=True,
    )
    raw = out.stdout.decode("utf-8", errors="replace")
    try:
        return json.loads(raw)
    except json.JSONDecodeError:
        print(f"  ! не распарсить /analyze: {raw[:200]}", file=sys.stderr)
        return {"risks": [], "overall_risk_level": "error"}


def norm(s: str) -> str:
    s = s.lower().replace("ё", "е")
    s = re.sub(r"[^\w%]+", " ", s)
    return re.sub(r"\s+", " ", s).strip()


def words(s: str) -> set[str]:
    return {w for w in norm(s).split() if len(w) > 2}


def detects(phrase: str, fragment: str, description: str) -> bool:
    """ЗАМОРОЖЕННОЕ правило детекции (recall меряет «поймала ли система претензию»,
    НЕ совпадение статьи — цитата считается отдельной метрикой).

    Нарушение считается обнаруженным, если выполнено хотя бы одно:
      (1) система описала всю претензию: ≥60% значимых слов golden-фразы есть в
          fragment+description риска;
      (2) фрагмент системы — под-спан претензии: ≥60% слов САМОГО фрагмента
          входят в golden-фразу (система флагнула часть той же претензии,
          напр. «гарантированную доходность» при golden «...за счёт аренды»).
    Симметрия (1)+(2) делает зачёт независимым от направления перекрытия.
    """
    pw = words(phrase)
    if not pw:
        return False
    blob = words(fragment + " " + description)
    if len(pw & blob) / len(pw) >= WORD_OVERLAP_THRESHOLD:
        return True
    fw = words(fragment)
    return bool(fw) and len(fw & pw) / len(fw) >= WORD_OVERLAP_THRESHOLD


_ART_RE = re.compile(r"ст\.?\s*(\d+)")


def article_cited(expected_article: str, risk_law_ref: str) -> bool:
    """Отдельная метрика точности цитаты: совпал ли номер статьи (или норма без
    номера статьи, напр. Указание ЦБ). НЕ влияет на recall."""
    exp = set(_ART_RE.findall(norm(expected_article)))
    got = set(_ART_RE.findall(norm(risk_law_ref)))
    if not exp:
        return True
    return bool(exp & got)


def main() -> None:
    set_name = sys.argv[1] if len(sys.argv) > 1 else "golden_set_benchmark.json"
    out_name = sys.argv[2] if len(sys.argv) > 2 else "benchmark_holdout.md"
    gs = json.loads((EVAL_DIR / set_name).read_text("utf-8"))
    materials = gs["materials"]

    tp = fn = 0
    tn = fp = 0
    cite_ok = 0  # из обнаруженных — сколько с верной статьёй (отдельная метрика)
    by_tier: dict[str, list[int]] = {}  # tier -> [detected, total]
    lines = ["# H4 benchmark — отчёт (frozen scoring: detection vs citation)\n"]
    sidecar: dict[str, dict] = {}
    fn_list: list[str] = []
    fp_list: list[str] = []

    for idx, m in enumerate(materials):
        if idx:
            time.sleep(MATERIAL_PAUSE_SEC)
        text = (EVAL_DIR / m["file"]).read_text("utf-8")
        resp = analyze_via_container(text)
        risks = resp.get("risks", []) or []
        sidecar[m["id"]] = resp
        tier = m.get("length_tier", "?")
        by_tier.setdefault(tier, [0, 0])
        print(f"→ {m['id']} ({tier}, {m.get('chars','?')} симв): {len(risks)} рисков")
        lines.append(f"\n## {m['id']} — {tier}, {m.get('chars','?')} симв — {len(risks)} рисков")

        # нарушения (recall = детекция претензии; статья — отдельно)
        for ev in m.get("expected_violations", []):
            hit_risk = None
            for r in risks:
                if detects(ev["phrase"], r.get("fragment", ""), r.get("description", "")):
                    hit_risk = r
                    break
            by_tier[tier][1] += 1
            if hit_risk is not None:
                tp += 1
                by_tier[tier][0] += 1
                cited = article_cited(ev["article"], str(hit_risk.get("law_reference", "")))
                cite_ok += 1 if cited else 0
                mark = "✅TP" + ("" if cited else " (цитата статьи иная)")
                lines.append(f"  - {mark} [{ev['bank_id']}] «{ev['phrase'][:50]}» (ожид. {ev['article']}; дано {hit_risk.get('law_reference','—')})")
            else:
                fn += 1
                fn_list.append(f"{m['id']}/{ev['bank_id']}: {ev['phrase'][:60]}")
                lines.append(f"  - ❌ FN [{ev['bank_id']}] «{ev['phrase'][:50]}» ({ev['article']})")

        # дистракторы (specificity) — FP если фрагмент риска пересекает дистрактор
        for d in m.get("distractors", []):
            flagged = any(detects(d["phrase"], r.get("fragment", ""), "") for r in risks)
            if flagged:
                fp += 1
                fp_list.append(f"{m['id']}/{d['bank_id']}: {d['phrase'][:60]}")
                lines.append(f"  - 🔴 FP [{d['bank_id']}] «{d['phrase'][:50]}» (дистрактор флагнут)")
            else:
                tn += 1

    n_v = tp + fn
    n_d = tn + fp
    recall = tp / n_v if n_v else 0.0
    spec = tn / n_d if n_d else 0.0
    rci = wilson_ci(tp, n_v) if n_v else (0, 0)
    sci = wilson_ci(tn, n_d) if n_d else (0, 0)
    cite_rate = cite_ok / tp if tp else 0.0

    summary = [f"\n## Итог (N_наруш={n_v}, N_дистр={n_d})"]
    summary.append(f"- **recall** (детекция претензии) = {tp}/{n_v} = {fmt_ci(recall, rci)}  [порог 80%, ниж.CI ≥65%]")
    summary.append(f"- **specificity** = {tn}/{n_d} = {fmt_ci(spec, sci)}  [порог 85%, ниж.CI ≥70%]")
    summary.append(f"- **citation-accuracy** (из обнаруженных — верная статья) = {cite_ok}/{tp} = {(cite_rate):.0%}  [отдельная метрика, не влияет на recall]")
    summary.append("\n### recall по тирам длины (length-sensitivity)")
    for tier in ["short", "medium", "long", "xlong"]:
        if tier in by_tier:
            d, t = by_tier[tier]
            summary.append(f"- {tier}: {d}/{t} = {(d/t if t else 0):.0%}")
    if fn_list:
        summary.append("\n### Пропуски (FN):")
        summary += [f"  - {x}" for x in fn_list]
    if fp_list:
        summary.append("\n### Ложные срабатывания (FP):")
        summary += [f"  - {x}" for x in fp_list]

    lines = [lines[0]] + summary + lines[1:]
    out = EVAL_DIR / out_name
    out.write_text("\n".join(lines), encoding="utf-8")
    out.with_suffix(".json").write_text(json.dumps(sidecar, ensure_ascii=False, indent=2), "utf-8")
    print("\n".join(summary))
    print(f"\nОтчёт: {out}")


if __name__ == "__main__":
    main()
