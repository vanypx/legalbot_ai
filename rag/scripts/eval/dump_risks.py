#!/usr/bin/env python3
"""Прогон golden set + полный дамп каждого риска с пометкой:
   ✅EXPECTED / 🔴KNOWN-FP / ❓UNCLASSIFIED — для ручного разбора precision.
"""
from __future__ import annotations
import json, subprocess, sys
from pathlib import Path

EVAL = Path(__file__).resolve().parent
CONT = "legalbot_ai-rag-1"


def analyze(text: str) -> dict:
    subprocess.run(["docker", "exec", "-i", CONT, "sh", "-c", "cat > /tmp/_m.txt"],
                   input=text.encode(), check=True)
    out = subprocess.run(
        ["docker", "exec", CONT, "curl", "-s", "-X", "POST",
         "http://localhost:8000/analyze", "-F", "text=</tmp/_m.txt", "-F", "top_k=10"],
        capture_output=True, check=True)
    try:
        return json.loads(out.stdout.decode("utf-8", "replace"))
    except json.JSONDecodeError:
        return {"risks": []}


def blob(r: dict) -> str:
    return " ".join(str(r.get(k, "")) for k in ("law_reference", "fragment", "description", "suggestion")).lower()


def hit(b: str, kws: list[str]) -> bool:
    return any(k.lower() in b for k in kws)


def main() -> None:
    gs = json.loads((EVAL / "golden_set.json").read_text("utf-8"))
    for m in gs["materials"]:
        text = (EVAL / m["file"]).read_text("utf-8")
        print(f"\n{'='*78}\n{m['id']} — {m['title']}\n{'='*78}", flush=True)
        resp = analyze(text)
        risks = resp.get("risks", []) or []
        exp_kw = {ev["id"]: ev["match_keywords"] for ev in m["expected_violations"]}
        fp_kw = {fp["id"]: fp["match_keywords"] for fp in m["false_positives"]}
        for i, r in enumerate(risks, 1):
            b = blob(r)
            tags = [eid for eid, kw in exp_kw.items() if hit(b, kw)]
            fps = [fid for fid, kw in fp_kw.items() if hit(b, kw)]
            mark = f"✅EXPECTED({','.join(tags)})" if tags else (f"🔴KNOWN-FP({','.join(fps)})" if fps else "❓UNCLASSIFIED")
            print(f"\n[{i}] {mark}  {r.get('risk_level','?').upper()} — {r.get('law_reference','')}")
            print(f"    «{r.get('fragment','')}»")
            print(f"    {r.get('description','')}")


if __name__ == "__main__":
    main()
