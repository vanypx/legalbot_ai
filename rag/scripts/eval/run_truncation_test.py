#!/usr/bin/env python3
"""Контролируемый length/truncation-тест (H4, length-sensitivity).

Дизайн: одно известное нарушение вставляется в КОНЕЦ рекламного материала; перед ним —
нейтральный наполнитель (без нарушений) варьируемой длины. Меряем, детектится ли нарушение
как функция общей длины. Гипотеза: при длине > MAX_AD_TEXT_LEN (50 000) хвост обрезается и
нарушение не детектируется.

Контроль: то же нарушение в НАЧАЛЕ 55k-документа — должно детектироваться (доказывает, что
причина в обрезке хвоста, а не в неспособности обработать длинный текст).

Запуск: python3 rag/scripts/eval/run_truncation_test.py
"""
from __future__ import annotations
import json, re, subprocess, sys, time
from pathlib import Path

RAG = "legalbot_ai-rag-1"
VIOLATION = "Мы гарантируем доходность 30% годовых каждому инвестору без всякого риска."
VIOL_KEY = ["гарантируем", "доходность", "30%"]
# нейтральный наполнитель — описание услуг без нарушений
FILLER = ("Наша компания работает на рынке коллективных инвестиций. Мы предлагаем клиентам "
          "сопровождение, консультации специалистов и удобный личный кабинет. Офисы расположены "
          "в крупных городах. Подробную информацию можно получить у менеджеров. ")
HEAD = "Инвестиционная компания «Горизонт» приглашает к сотрудничеству.\n\n"
FOOT = "\n\nООО «Горизонт». Сайт: horizont-invest.ru. Реклама."


def analyze(text: str) -> list[dict]:
    subprocess.run(["docker", "exec", "-i", RAG, "sh", "-c", "cat > /tmp/_t.txt"],
                   input=text.encode("utf-8"), check=True)
    out = subprocess.run(["docker", "exec", RAG, "curl", "-s", "-X", "POST",
                          "http://localhost:8000/analyze", "-F", "text=</tmp/_t.txt", "-F", "top_k=10"],
                         capture_output=True, check=True)
    try:
        return json.loads(out.stdout.decode("utf-8", "replace")).get("risks", []) or []
    except json.JSONDecodeError:
        return []


def detected(risks: list[dict]) -> bool:
    blob = " ".join(f"{r.get('fragment','')} {r.get('description','')}" for r in risks).lower()
    return sum(1 for k in VIOL_KEY if k in blob) >= 2


def build(length: int, at_end: bool = True) -> str:
    reps = max(1, (length - len(HEAD) - len(FOOT) - len(VIOLATION)) // len(FILLER))
    body = FILLER * reps
    inner = (body + "\n\n" + VIOLATION) if at_end else (VIOLATION + "\n\n" + body)
    return HEAD + inner + FOOT


def main() -> None:
    lengths = [1000, 5000, 15000, 30000, 48000, 55000]
    lines = ["# Length/truncation-тест (нарушение в конце, лимит MAX_AD_TEXT_LEN=50000)\n",
             "| длина (симв) | нарушение в конце детектировано |", "|---|---|"]
    print("Нарушение в КОНЦЕ, варьируем длину:")
    for L in lengths:
        text = build(L, at_end=True)
        det = detected(analyze(text))
        print(f"  ~{L}: {'✅ детект' if det else '❌ пропуск'} (факт. длина {len(text)})")
        lines.append(f"| ~{L} (факт. {len(text)}) | {'✅ да' if det else '❌ нет'} |")
        time.sleep(8)
    # контроль: нарушение в НАЧАЛЕ 55k
    text = build(55000, at_end=False)
    det_start = detected(analyze(text))
    print(f"\nКонтроль — нарушение в НАЧАЛЕ 55k: {'✅ детект' if det_start else '❌ пропуск'}")
    lines.append(f"\n**Контроль:** нарушение в НАЧАЛЕ 55k-документа — {'✅ детектировано' if det_start else '❌ пропущено'} "
                 f"(если детектировано — подтверждает, что причина пропусков в обрезке хвоста, а не в длине как таковой).")
    out = Path(__file__).resolve().parent / "truncation_test.md"
    out.write_text("\n".join(lines), encoding="utf-8")
    print(f"\nОтчёт: {out}")


if __name__ == "__main__":
    main()
