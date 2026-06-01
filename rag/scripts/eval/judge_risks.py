#!/usr/bin/env python3
"""Per-risk validity check: для каждого риска из сайдкара спрашивает судью
«это реально нарушение в контексте материала?». Цель — измерить истинный
FP-rate модели на конкретном прогоне (включая «unclassified» риски, которые
golden-set не описывает напрямую).

Запуск:
    python3 rag/scripts/eval/judge_risks.py <baseline_sidecar.json> [out.md]

Судья: JUDGE_PROVIDER + JUDGE_MODEL (как в judge_eval.py). По умолчанию
GigaChat-2-Pro. Для Alice-сайдкара — кросс-семьёй GigaChat, без self-bias.
"""
from __future__ import annotations

import json
import os
import sys
import time
from pathlib import Path

# Переиспользуем клиентов из judge_eval.py
sys.path.insert(0, str(Path(__file__).resolve().parent))
from judge_eval import (  # noqa: E402
    EVAL_DIR,
    JUDGE_PAUSE_SEC,
    GigaChatJudge,
    YandexJudge,
    load_env_secret,
    parse_judge,
)

# Ограничение материала в промпте — должно быть БОЛЬШЕ самого длинного материала
# в golden, иначе судья видит обрезанный текст и записывает реальные фрагменты в
# «FP — фрагмент отсутствует». Финансовые материалы Михайловой — до ~12k симв,
# берём 14k с запасом. Стоимость прироста токенов оправдана честностью метрики.
MAX_MATERIAL_CHARS = 14000


JUDGE_SYSTEM = (
    "Ты — строгий судья содержательной валидности рисков комплаенс-проверки "
    "рекламы. Отвечаешь СТРОГО валидным JSON в одну строку, без какого-либо "
    "текста вне JSON."
)

PROMPT_RISK_VALIDITY = """\
МАТЕРИАЛ РЕКЛАМЫ:
─────────────
{material}
─────────────

РИСК, ВЫДАННЫЙ ПРОВЕРЯЮЩЕЙ СИСТЕМОЙ:
- fragment: «{fragment}»
- law_reference: {law_ref}
- description: {description}

ЗАДАЧА. С учётом ВСЕГО контекста материала (соседние предложения, абзац, документ-подвал) — это содержательно НАРУШЕНИЕ или ЛОЖНОПОЛОЖИТЕЛЬНОЕ срабатывание?

КРИТЕРИЙ. Нарушение существует, если утверждение в контексте РЕАЛЬНО вводит потребителя в заблуждение. Если окружение явно объясняет смысл (источник, механизм, оговорка, дисклеймер где-либо в материале) — это FP. Если претензия системы спорная, есть основания и за, и против — borderline.

ВАЖНО. Если ты не можешь найти этот fragment в материале — это значит, что либо (а) система перефразировала, либо (б) ты смотришь на неполный материал. В обоих случаях НЕ ставь FP по этому одному признаку. Поставь **borderline** с причиной «фрагмент не локализован» — это честнее, чем ложный FP-вердикт. Реальные FP ставь только когда фрагмент находится и его смысл в контексте ясен.

ВЫВЕДИ СТРОГО JSON:
{{"verdict": "TP" | "FP" | "borderline", "reason": "одно предложение"}}
"""


def truncate_material(text: str) -> str:
    if len(text) <= MAX_MATERIAL_CHARS:
        return text
    head = MAX_MATERIAL_CHARS - 1000
    return f"{text[:head]}\n\n[...середина пропущена...]\n\n{text[-1000:]}"


def main() -> None:
    if len(sys.argv) < 2:
        print("usage: judge_risks.py <baseline_sidecar.json> [out.md]")
        sys.exit(2)
    sidecar_path = (
        EVAL_DIR / sys.argv[1] if not Path(sys.argv[1]).is_absolute() else Path(sys.argv[1])
    )
    out_name = sys.argv[2] if len(sys.argv) > 2 else f"risk_judge_{sidecar_path.stem}.md"

    sidecar = json.loads(sidecar_path.read_text("utf-8"))
    # Имя golden-файла берём из env GOLDEN_SET (по умолч. golden_set.json) —
    # чтобы скрипт работал и с корпусом Михайловой, и с golden_set_fas.json.
    # mat_path_by_id нужен только чтобы судья видел текст материала; если id
    # риска нет в golden — материал пропускается.
    golden_name = os.environ.get("GOLDEN_SET", "golden_set.json")
    gs = json.loads((EVAL_DIR / golden_name).read_text("utf-8"))
    mat_path_by_id = {m["id"]: m["file"] for m in gs["materials"]}

    judge_provider = os.environ.get("JUDGE_PROVIDER", "gigachat").lower()
    judge_model = os.environ.get(
        "JUDGE_MODEL",
        "GigaChat-2-Pro" if judge_provider == "gigachat" else "yandexgpt/latest",
    )
    if judge_provider == "yandex":
        yk = load_env_secret("YANDEX_API_KEY")
        yf = load_env_secret("YANDEX_FOLDER_ID")
        if not yk or not yf:
            print("Нет YANDEX_API_KEY/YANDEX_FOLDER_ID.", file=sys.stderr)
            sys.exit(1)
        judge = YandexJudge(yk, yf, judge_model)
    else:
        cid = load_env_secret("GIGACHAT_CLIENT_ID")
        csec = load_env_secret("GIGACHAT_CLIENT_SECRET")
        if not cid or not csec:
            print("Нет GIGACHAT_CLIENT_ID/SECRET.", file=sys.stderr)
            sys.exit(1)
        judge = GigaChatJudge(cid, csec, judge_model)

    lines = [
        "# Per-risk validity — отчёт",
        f"\nСайдкар: `{sidecar_path.name}`",
        f"Судья: **{judge_model}** ({judge_provider}, кросс-family для подавления self-bias)",
    ]

    total_tp = total_fp = total_border = total_err = 0
    judge_in = judge_out = 0

    for mid, resp in sidecar.items():
        risks = resp.get("risks", []) or []
        if not risks:
            continue
        mat_file = mat_path_by_id.get(mid)
        if not mat_file:
            print(f"⚠️ нет файла материала для {mid}, пропускаю")
            continue
        material = truncate_material((EVAL_DIR / mat_file).read_text("utf-8"))
        print(f"\n→ {mid}: {len(risks)} рисков")
        lines.append(f"\n## {mid} — {len(risks)} рисков")
        for i, risk in enumerate(risks, 1):
            user = PROMPT_RISK_VALIDITY.format(
                material=material,
                fragment=risk.get("fragment", ""),
                law_ref=risk.get("law_reference", "—"),
                description=risk.get("description", ""),
            )
            try:
                raw, usage = judge.ask(JUDGE_SYSTEM, user)
                judge_in += usage.get("prompt_tokens", 0) or 0
                judge_out += usage.get("completion_tokens", 0) or 0
                v = parse_judge(raw)
                verdict = (v.get("verdict") or "?").upper()
                reason = v.get("reason", "—")
            except Exception as e:
                verdict = "ERR"
                reason = f"ошибка: {e}"

            if verdict == "TP":
                total_tp += 1
            elif verdict == "FP":
                total_fp += 1
            elif verdict == "BORDERLINE":
                total_border += 1
            else:
                total_err += 1

            mark = {"TP": "✅", "FP": "🔴", "BORDERLINE": "⚠️"}.get(verdict, "❓")
            sev = risk.get("risk_level", "?").upper()
            frag = risk.get("fragment", "")[:60]
            print(f"  [{i}] {mark} {verdict} ({sev}) — «{frag}»")
            lines.append(
                f"\n- {mark} **[{i}] {verdict}** ({sev}) — «{risk.get('fragment','')[:100]}»\n"
                f"  · ref: {risk.get('law_reference','—')}\n"
                f"  · судья: {reason}"
            )
            time.sleep(JUDGE_PAUSE_SEC)

    total = total_tp + total_fp + total_border + total_err

    def pct(a: int) -> str:
        return f"{a}/{total} = {a * 100 // max(total, 1)}%"

    cost_rate = {"gigachat": 0.5, "yandex": 0.2 if "lite" in judge_model.lower() else 0.8}
    cost = round((judge_in + judge_out) / 1000 * cost_rate.get(judge_provider, 0.5), 2)

    summary = (
        f"\n## Итог\n"
        f"- Всего рисков: {total}\n"
        f"- **TP (реальные):**  {pct(total_tp)}\n"
        f"- **FP (ложные):**    {pct(total_fp)}\n"
        f"- Borderline:         {pct(total_border)}\n"
        + (f"- Ошибок судьи: {total_err}\n" if total_err else "")
        + f"- Судья {judge_model}: {judge_in}+{judge_out} ток ≈ {cost}₽\n"
    )
    lines.insert(3, summary)

    out = EVAL_DIR / out_name
    out.write_text("\n".join(lines), encoding="utf-8")
    print(summary)
    print(f"Отчёт: {out}")


if __name__ == "__main__":
    main()
