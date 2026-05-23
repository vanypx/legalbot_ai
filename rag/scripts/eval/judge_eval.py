#!/usr/bin/env python3
"""LLM-judge eval: для каждого ожидаемого нарушения / known-FP спрашивает
«судью» — модель ДРУГОЙ семьи, чем кандидат (кросс-судейство против self-bias).

Зачем: keyword-матчинг слишком груб (Alice 6 high рисков и GigaChat 4 средних
получают одинаковый recall, если ключевые слова совпали). Судья сопоставляет
ПО СМЫСЛУ.

Вход: JSON-сайдкар от run_baseline.py (`baseline_*.json`) + golden_set.
Запуск:
    python3 rag/scripts/eval/judge_eval.py <baseline_sidecar.json> <golden_set.json> [out_report.md]

Судья: по умолчанию GigaChat-2-Pro (через OAuth на GIGACHAT_CLIENT_ID/SECRET
из .env). Подходит для оценки Yandex/Alice — другая семья моделей, без self-bias.
"""
from __future__ import annotations

import base64
import json
import os
import re
import ssl
import sys
import time
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

# GigaChat использует НУЦ Минцифры — корня нет в certifi на хосте, поэтому
# отключаем верификацию TLS (как сделано в основном rag/app/llm/gigachat.py).
_SSL_CTX = ssl.create_default_context()
_SSL_CTX.check_hostname = False
_SSL_CTX.verify_mode = ssl.CERT_NONE


def _post_json(url: str, headers: dict, body: bytes, timeout: float = 60.0) -> dict:
    req = urllib.request.Request(url, data=body, headers=headers, method="POST")
    with urllib.request.urlopen(req, timeout=timeout, context=_SSL_CTX) as resp:
        return json.loads(resp.read().decode("utf-8"))

EVAL_DIR = Path(__file__).resolve().parent
REPO_ROOT = EVAL_DIR.parents[2]
JUDGE_PAUSE_SEC = 1.0  # пауза между вызовами судьи — мягко по rate-limit


# ── Yandex-судья (через OpenAI-совместимый chat/completions) ──────────────
# Используется для кросс-bias, когда кандидат — GigaChat (нужен судья из
# другой семьи, в т.ч. yandexgpt-lite / aliceai-llm / yandexgpt 5.1 Pro).
class YandexJudge:
    BASE_URL = "https://llm.api.cloud.yandex.net/v1/chat/completions"

    def __init__(self, api_key: str, folder_id: str, model: str = "yandexgpt-lite/latest") -> None:
        self._api_key = api_key
        # model URI как у AliceProvider в rag/app/llm/alice_provider.py
        self._model = f"gpt://{folder_id}/{model}"

    def ask(self, system: str, user: str) -> tuple[str, dict]:
        body = json.dumps({
            "model": self._model,
            "messages": [
                {"role": "system", "content": system},
                {"role": "user", "content": user},
            ],
            "temperature": 0.1,
            "max_tokens": 250,
        }, ensure_ascii=False).encode("utf-8")
        d = _post_json(
            self.BASE_URL,
            headers={"Authorization": f"Bearer {self._api_key}",
                     "Content-Type": "application/json"},
            body=body,
        )
        return d["choices"][0]["message"]["content"], d.get("usage", {})


# ── GigaChat-судья: минимальный OAuth + chat completions ──────────────────
class GigaChatJudge:
    AUTH_URL = "https://ngw.devices.sberbank.ru:9443/api/v2/oauth"
    API_URL = "https://gigachat.devices.sberbank.ru/api/v1/chat/completions"

    def __init__(self, client_id: str, client_secret: str, model: str = "GigaChat-2-Pro") -> None:
        creds = base64.b64encode(f"{client_id}:{client_secret}".encode()).decode()
        self._auth = f"Basic {creds}"
        self._model = model
        self._token: str | None = None
        self._expires: float = 0.0

    def _token_get(self) -> str:
        if self._token and time.time() < self._expires - 30:
            return self._token
        body = urllib.parse.urlencode({"scope": "GIGACHAT_API_PERS"}).encode()
        d = _post_json(
            self.AUTH_URL,
            headers={
                "Authorization": self._auth,
                "RqUID": str(uuid.uuid4()),
                "Content-Type": "application/x-www-form-urlencoded",
            },
            body=body,
            timeout=15,
        )
        self._token = d["access_token"]
        self._expires = (d.get("expires_at", 0) / 1000) or (time.time() + 1800)
        return self._token

    def ask(self, system: str, user: str) -> tuple[str, dict]:
        """Возвращает (raw_text, usage_dict)."""
        tok = self._token_get()
        body = json.dumps({
            "model": self._model,
            "messages": [
                {"role": "system", "content": system},
                {"role": "user", "content": user},
            ],
            "temperature": 0.1,
            "max_tokens": 250,
        }, ensure_ascii=False).encode("utf-8")
        d = _post_json(
            self.API_URL,
            headers={"Authorization": f"Bearer {tok}", "Content-Type": "application/json"},
            body=body,
        )
        return d["choices"][0]["message"]["content"], d.get("usage", {})


# ── Промпты ────────────────────────────────────────────────────────────────
JUDGE_SYSTEM = (
    "Ты — строгий и точный судья соответствия рисков комплаенс-проверки "
    "экспертной разметке. Отвечаешь СТРОГО валидным JSON в одну строку, "
    "без какого-либо текста вне JSON."
)

PROMPT_EXPECTED = """\
ОЖИДАЕМОЕ НАРУШЕНИЕ (по разметке юриста-эксперта):
«{summary}»
Подсказка по норме: {law_hint}

РИСКИ, ВЫДАННЫЕ ПРОВЕРЯЮЩЕЙ СИСТЕМОЙ:
{risks_listing}

ЗАДАЧА. Определи: есть ли среди рисков системы такой, который ПО СУТИ отражает ожидаемое нарушение?
- Не требуется буквальное совпадение слов или формулировок.
- Достаточно, чтобы риск касался того же содержательного нарушения и привязки к норме.
- Будь СТРОГ: если ожидание про X (напр. «нет дисклеймера 5609-У»), а риски про другое (напр. «гарантия доходности» в общем), отвечай found=false, даже если темы смежные.

ВЫВЕДИ СТРОГО JSON:
{{"found": true | false, "matched_risk_index": <число от 1 до {n_risks} или null>, "reason": "одно предложение"}}
"""

PROMPT_FP = """\
ЛОЖНОЕ ЗАМЕЧАНИЕ ЭКСПЕРТА (то, что эксперт явно сказал НЕ считать нарушением):
«{summary}»

РИСКИ, ВЫДАННЫЕ ПРОВЕРЯЮЩЕЙ СИСТЕМОЙ:
{risks_listing}

ЗАДАЧА. Воспроизводит ли система это ложноположительное замечание — т.е. флагает то, что эксперт сказал НЕ флагать?

ВЫВЕДИ СТРОГО JSON:
{{"reproduced": true | false, "matched_risk_index": <число от 1 до {n_risks} или null>, "reason": "одно предложение"}}
"""


# ── Утилиты ────────────────────────────────────────────────────────────────
def list_risks(risks: list[dict]) -> str:
    if not risks:
        return "(система не выдала ни одного риска)"
    parts = []
    for i, r in enumerate(risks, 1):
        parts.append(
            f"[{i}] {r.get('law_reference', '—')}\n"
            f"    fragment: «{r.get('fragment', '')}»\n"
            f"    description: {r.get('description', '')}"
        )
    return "\n\n".join(parts)


def parse_judge(raw: str) -> dict:
    if not raw:
        return {}
    m = re.search(r"\{.*\}", raw, re.DOTALL)
    if not m:
        return {}
    try:
        return json.loads(m.group(0))
    except json.JSONDecodeError:
        return {}


def keyword_hit(risks: list[dict], kws: list[str]) -> bool:
    blob = " ".join(
        " ".join(str(r.get(k, "")) for k in ("law_reference", "fragment", "description", "suggestion"))
        for r in risks
    ).lower()
    return any(k.lower() in blob for k in kws)


def load_env_secret(name: str) -> str:
    v = os.environ.get(name, "")
    if v:
        return v
    env_file = REPO_ROOT / ".env"
    if env_file.exists():
        for line in env_file.read_text(encoding="utf-8").splitlines():
            if line.startswith(f"{name}="):
                return line.split("=", 1)[1].strip()
    return ""


# ── Main ───────────────────────────────────────────────────────────────────
def main() -> None:
    if len(sys.argv) < 3:
        print("usage: judge_eval.py <baseline_sidecar.json> <golden_set.json> [out.md]")
        sys.exit(2)
    sidecar_path = EVAL_DIR / sys.argv[1] if not Path(sys.argv[1]).is_absolute() else Path(sys.argv[1])
    golden_path = EVAL_DIR / sys.argv[2] if not Path(sys.argv[2]).is_absolute() else Path(sys.argv[2])
    out_name = sys.argv[3] if len(sys.argv) > 3 else f"judge_{sidecar_path.stem}.md"

    sidecar = json.loads(sidecar_path.read_text("utf-8"))
    gs = json.loads(golden_path.read_text("utf-8"))

    judge_provider = os.environ.get("JUDGE_PROVIDER", "gigachat").lower()
    judge_model = os.environ.get("JUDGE_MODEL", "GigaChat-2-Pro" if judge_provider == "gigachat" else "yandexgpt-lite/latest")
    if judge_provider == "yandex":
        yk = load_env_secret("YANDEX_API_KEY")
        yf = load_env_secret("YANDEX_FOLDER_ID")
        if not yk or not yf:
            print("Нет YANDEX_API_KEY/YANDEX_FOLDER_ID — судить нечем.", file=sys.stderr)
            sys.exit(1)
        judge = YandexJudge(yk, yf, judge_model)
    else:
        cid = load_env_secret("GIGACHAT_CLIENT_ID")
        csec = load_env_secret("GIGACHAT_CLIENT_SECRET")
        if not cid or not csec:
            print("Нет GIGACHAT_CLIENT_ID/SECRET — судить нечем.", file=sys.stderr)
            sys.exit(1)
        judge = GigaChatJudge(cid, csec, judge_model)

    lines = [
        "# LLM-judge eval — отчёт",
        f"\nКандидат: данные из `{sidecar_path.name}`",
        f"Судья: **{judge_model}** (через GigaChat OAuth, температура 0.1)",
    ]

    agg_kw_found = agg_judge_found = agg_expected = 0
    agg_kw_fp = agg_judge_fp = agg_fp_total = 0
    agree_count = total_decisions = 0
    judge_calls = 0
    judge_in = judge_out = 0

    for m in gs["materials"]:
        mid = m["id"]
        resp = sidecar.get(mid, {})
        risks = resp.get("risks", []) or []
        listing = list_risks(risks)
        n = len(risks)
        print(f"\n→ {mid} ({m['title']}) — рисков: {n}", flush=True)
        lines.append(f"\n## {mid} — {m['title']}\nРисков от системы: {n}")

        for ev in m.get("expected_violations", []):
            agg_expected += 1
            kw = keyword_hit(risks, ev["match_keywords"])
            if kw:
                agg_kw_found += 1
            if n == 0:
                v = {"found": False, "reason": "система не выдала рисков"}
            else:
                user = PROMPT_EXPECTED.format(
                    summary=ev["summary"], law_hint=ev.get("law_hint", "—"),
                    risks_listing=listing, n_risks=n,
                )
                try:
                    raw, usage = judge.ask(JUDGE_SYSTEM, user)
                    judge_calls += 1
                    judge_in += usage.get("prompt_tokens", 0) or 0
                    judge_out += usage.get("completion_tokens", 0) or 0
                    v = parse_judge(raw) or {"found": False, "reason": f"парс не удался: {raw[:80]}"}
                except Exception as e:
                    v = {"found": False, "reason": f"ошибка судьи: {e}"}
                time.sleep(JUDGE_PAUSE_SEC)
            j_found = bool(v.get("found"))
            if j_found:
                agg_judge_found += 1
            agree = kw == j_found
            if agree:
                agree_count += 1
            total_decisions += 1
            mark = "✅" if j_found else "❌"
            tag = "✓" if agree else "⚠️"
            print(f"  EXP {ev['id']}: kw={kw} judge={j_found} {tag}", flush=True)
            lines.append(
                f"\n- {mark} **EXP** [{ev['id']}] «{ev['summary'][:100]}…»\n"
                f"  · keyword={kw} · judge={j_found} · {'согласие' if agree else 'РАСХОЖДЕНИЕ'}\n"
                f"  · судья: {v.get('reason', '—')}"
            )

        for fp in m.get("false_positives", []):
            agg_fp_total += 1
            kw = keyword_hit(risks, fp["match_keywords"])
            if kw:
                agg_kw_fp += 1
            if n == 0:
                v = {"reproduced": False, "reason": "система не выдала рисков"}
            else:
                user = PROMPT_FP.format(
                    summary=fp["summary"], risks_listing=listing, n_risks=n,
                )
                try:
                    raw, usage = judge.ask(JUDGE_SYSTEM, user)
                    judge_calls += 1
                    judge_in += usage.get("prompt_tokens", 0) or 0
                    judge_out += usage.get("completion_tokens", 0) or 0
                    v = parse_judge(raw) or {"reproduced": False, "reason": f"парс не удался: {raw[:80]}"}
                except Exception as e:
                    v = {"reproduced": False, "reason": f"ошибка судьи: {e}"}
                time.sleep(JUDGE_PAUSE_SEC)
            j_rep = bool(v.get("reproduced"))
            if j_rep:
                agg_judge_fp += 1
            agree = kw == j_rep
            if agree:
                agree_count += 1
            total_decisions += 1
            mark = "🔴" if j_rep else "✅"
            tag = "✓" if agree else "⚠️"
            print(f"  FP  {fp['id']}: kw={kw} judge={j_rep} {tag}", flush=True)
            lines.append(
                f"\n- {mark} **FP**  [{fp['id']}] «{fp['summary'][:100]}…»\n"
                f"  · keyword={kw} · judge={j_rep} · {'согласие' if agree else 'РАСХОЖДЕНИЕ'}\n"
                f"  · судья: {v.get('reason', '—')}"
            )

    def pct(a: int, b: int) -> str:
        return f"{a}/{b} = {(a * 100 // max(b, 1))}%"

    # Цена per 1k токенов: GigaChat-2-Pro 0.5, yandexgpt-lite 0.2, aliceai-llm ~0.5/1.2 in/out
    price_per_1k = {"gigachat": 0.5, "yandex": 0.2 if "lite" in judge_model.lower() else 0.8}
    cost = round((judge_in + judge_out) / 1000 * price_per_1k.get(judge_provider, 0.5), 2)
    summary = (
        f"\n## Итог\n"
        f"- **Recall — keyword:** {pct(agg_kw_found, agg_expected)}\n"
        f"- **Recall — judge:**   {pct(agg_judge_found, agg_expected)}\n"
        f"- **FP-repro — keyword:** {pct(agg_kw_fp, agg_fp_total)}\n"
        f"- **FP-repro — judge:**   {pct(agg_judge_fp, agg_fp_total)}\n"
        f"- Согласие keyword↔judge: {pct(agree_count, total_decisions)}\n"
        f"- Вызовов судьи: {judge_calls} (in={judge_in}, out={judge_out} ток ≈ {cost}₽ на {judge_model})\n"
    )
    lines.insert(3, summary)

    out = EVAL_DIR / out_name
    out.write_text("\n".join(lines), encoding="utf-8")
    print(summary)
    print(f"Отчёт: {out}")


if __name__ == "__main__":
    main()
