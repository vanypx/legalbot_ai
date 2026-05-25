"""H3b — нагрузочный тест end-to-end на /analyze/stream.

Что делает:
  - Для каждой точки concurrency c из CONCURRENCY_LEVELS:
    - warm-up (1 запрос),
    - параллельно отправляет N материалов через httpx.AsyncClient + Semaphore(c),
    - читает SSE-стрим до закрытия,
    - замеряет: TTFB, time-to-first-risk, total_ms, risks_count, error_code.
  - Сохраняет per-request лог в reports/runs.jsonl и сводный report.json.

Тест end-to-end: multipart upload файла + потребление SSE до [DONE] —
тот же путь, что у пользователя через UI (без браузерного rendering).

Перед запуском:
  1. В .env установить ALICE_MODEL=yandexgpt-lite/latest (или другую модель для теста),
     LLM_PROVIDER=alice (через Yandex FM endpoint).
  2. Поднять docker-compose: `docker compose up -d rag postgres`.
  3. Подождать ~10 сек чтобы сервис прогрелся.
  4. Запустить: `python3 load_test.py --mode pilot` (pilot, 10 запросов)
     или `python3 load_test.py --mode full` (full, 125 запросов).

Аргументы:
  --mode {pilot, full}     pilot = 5 материалов × {1, 5} = 10 анализов
                            full = 25 материалов × {1, 2, 5, 10, 20} = 125 анализов
  --base-url URL            адрес бэкенда (default: http://localhost:8000)
  --output FILE             путь к JSONL логу (default: reports/runs.jsonl)
"""

from __future__ import annotations

import argparse
import asyncio
import json
import sys
import time
from datetime import datetime
from pathlib import Path

import httpx

ROOT = Path(__file__).parent
CORPUS_DIR = ROOT / "corpus"
REPORTS_DIR = ROOT / "reports"
REPORTS_DIR.mkdir(exist_ok=True)

DEFAULT_BASE_URL = "http://localhost:8000"
ENDPOINT = "/analyze/stream"
REQUEST_TIMEOUT = 180.0  # секунд на один запрос end-to-end


def _content_type(suffix: str) -> str:
    return {
        ".pdf": "application/pdf",
        ".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        ".txt": "text/plain",
    }.get(suffix.lower(), "application/octet-stream")


async def make_request(
    client: httpx.AsyncClient,
    base_url: str,
    material_path: Path,
    request_id: int,
) -> dict:
    """Один end-to-end запрос: multipart upload + SSE consume до закрытия."""
    t_start = time.perf_counter()
    t_ttfb_ms: float | None = None
    t_ttfr_ms: float | None = None
    error_code: str | None = None
    risks_count = 0
    bytes_received = 0
    last_event_type: str | None = None

    file_bytes = material_path.read_bytes()
    files = {"file": (material_path.name, file_bytes, _content_type(material_path.suffix))}
    data = {"top_k": "5"}

    try:
        async with client.stream(
            "POST",
            f"{base_url}{ENDPOINT}",
            files=files,
            data=data,
            timeout=REQUEST_TIMEOUT,
        ) as resp:
            t_ttfb_ms = (time.perf_counter() - t_start) * 1000.0
            if resp.status_code != 200:
                error_code = f"http_{resp.status_code}"
                # дочитываем тело для логов
                async for _ in resp.aiter_bytes():
                    pass
            else:
                async for line in resp.aiter_lines():
                    if not line:
                        continue
                    bytes_received += len(line)
                    if not line.startswith("data:"):
                        continue
                    payload = line[5:].strip()
                    if payload == "[DONE]":
                        break
                    try:
                        event = json.loads(payload)
                    except json.JSONDecodeError:
                        continue
                    etype = event.get("type")
                    last_event_type = etype
                    if etype == "risk":
                        if t_ttfr_ms is None:
                            t_ttfr_ms = (time.perf_counter() - t_start) * 1000.0
                        risks_count += 1
                    elif etype == "done":
                        # Сервер прислал явное завершение
                        break
                    elif etype == "error":
                        error_code = f"server_error:{event.get('message', 'unknown')[:80]}"
                        break
    except httpx.TimeoutException:
        error_code = "client_timeout"
    except httpx.HTTPError as e:
        error_code = f"http_exception:{type(e).__name__}"
    except Exception as e:
        error_code = f"exception:{type(e).__name__}:{str(e)[:60]}"

    total_ms = (time.perf_counter() - t_start) * 1000.0

    return {
        "request_id": request_id,
        "material": material_path.name,
        "material_size_bytes": len(file_bytes),
        "ttfb_ms": round(t_ttfb_ms, 1) if t_ttfb_ms is not None else None,
        "ttfr_ms": round(t_ttfr_ms, 1) if t_ttfr_ms is not None else None,
        "total_ms": round(total_ms, 1),
        "risks_count": risks_count,
        "error_code": error_code,
        "last_event_type": last_event_type,
        "bytes_received": bytes_received,
        "finished_at": datetime.utcnow().isoformat() + "Z",
    }


async def run_point(
    base_url: str,
    materials: list[Path],
    concurrency: int,
    log_fp,
) -> list[dict]:
    """Прогон одной concurrency-точки с warm-up."""
    sem = asyncio.Semaphore(concurrency)
    counter = [0]

    async def task(client, m):
        async with sem:
            counter[0] += 1
            rid = counter[0]
            result = await make_request(client, base_url, m, rid)
            result["concurrency"] = concurrency
            log_fp.write(json.dumps(result, ensure_ascii=False) + "\n")
            log_fp.flush()
            status = "✓" if result["error_code"] is None else f"✗ {result['error_code']}"
            print(
                f"    [{rid:>3}/{len(materials)}] {result['material']:<14} "
                f"total={result['total_ms']/1000:.1f}s ttfr={'%.1fs' % (result['ttfr_ms']/1000) if result['ttfr_ms'] else '—':<6} "
                f"risks={result['risks_count']} {status}",
                flush=True,
            )
            return result

    limits = httpx.Limits(max_keepalive_connections=concurrency, max_connections=concurrency * 2)
    async with httpx.AsyncClient(limits=limits) as client:
        # Warm-up: 1 запрос на первом материале (не записываем в результаты)
        print(f"  → warm-up (1 req)...", flush=True)
        _ = await make_request(client, base_url, materials[0], request_id=0)
        # Главный прогон
        print(f"  → main run ({len(materials)} reqs at c={concurrency})...", flush=True)
        t0 = time.perf_counter()
        tasks = [task(client, m) for m in materials]
        results = await asyncio.gather(*tasks)
        elapsed = time.perf_counter() - t0
        print(f"  → wall_time={elapsed:.1f}s", flush=True)
    return results


def summarize_point(results: list[dict]) -> dict:
    """Сводка по одной concurrency-точке."""
    success = [r for r in results if r["error_code"] is None]
    errors = [r for r in results if r["error_code"]]
    error_breakdown: dict[str, int] = {}
    for r in errors:
        key = r["error_code"].split(":")[0]
        error_breakdown[key] = error_breakdown.get(key, 0) + 1
    success_ms = sorted([r["total_ms"] for r in success])

    def _percentile(arr, q):
        if not arr:
            return None
        idx = min(int(len(arr) * q), len(arr) - 1)
        return arr[idx]

    return {
        "n_total": len(results),
        "n_success": len(success),
        "n_errors": len(errors),
        "error_rate": round(len(errors) / len(results), 3) if results else None,
        "error_breakdown": error_breakdown,
        "p50_ms": _percentile(success_ms, 0.50),
        "p95_ms": _percentile(success_ms, 0.95),
        "p99_ms": _percentile(success_ms, 0.99),
        "max_ms": success_ms[-1] if success_ms else None,
        "min_ms": success_ms[0] if success_ms else None,
    }


async def main_async(args) -> None:
    if args.mode == "pilot":
        materials_n = 5
        concurrency_levels = [1, 5]
    elif args.mode == "full":
        materials_n = 25
        concurrency_levels = [1, 2, 5, 10, 20]
    else:
        sys.exit(f"Unknown mode: {args.mode}")

    all_materials = sorted(CORPUS_DIR.iterdir())
    all_materials = [m for m in all_materials if m.suffix.lower() in {".pdf", ".docx", ".txt"}]
    if len(all_materials) < materials_n:
        sys.exit(f"Не хватает материалов: {len(all_materials)} < {materials_n}")
    materials = all_materials[:materials_n]

    print(f"=== H3b concurrency load test ===")
    print(f"Mode: {args.mode}")
    print(f"Materials: {len(materials)} files")
    print(f"Concurrency levels: {concurrency_levels}")
    print(f"Total expected requests: {len(materials) * len(concurrency_levels)}")
    print(f"Base URL: {args.base_url}")
    print(f"Endpoint: {ENDPOINT}")
    print(f"Output: {args.output}")
    print()

    # Проверка доступности сервиса
    print("→ Health-check...")
    try:
        async with httpx.AsyncClient(timeout=5.0) as client:
            resp = await client.get(f"{args.base_url}/health")
            print(f"  status={resp.status_code} body={resp.text[:80]}")
    except Exception as e:
        sys.exit(f"Сервис недоступен на {args.base_url}: {e}")

    output_path = Path(args.output)
    output_path.parent.mkdir(parents=True, exist_ok=True)

    all_results = []
    summary_by_point = {}
    with output_path.open("w", encoding="utf-8") as log_fp:
        for c in concurrency_levels:
            print(f"\n=== Concurrency = {c} ===")
            results = await run_point(args.base_url, materials, c, log_fp)
            all_results.extend(results)
            s = summarize_point(results)
            summary_by_point[c] = s
            print(
                f"  ↳ summary: success={s['n_success']}/{s['n_total']}, "
                f"errors={s['error_breakdown'] or '—'}, "
                f"p50={s['p50_ms']/1000 if s['p50_ms'] else '—':.1f}s, "
                f"p95={s['p95_ms']/1000 if s['p95_ms'] else '—':.1f}s",
                flush=True,
            )
            if args.between_points_sleep > 0 and c != concurrency_levels[-1]:
                print(f"  → sleep {args.between_points_sleep}s between points...", flush=True)
                await asyncio.sleep(args.between_points_sleep)

    # Сводный отчёт
    report = {
        "mode": args.mode,
        "base_url": args.base_url,
        "endpoint": ENDPOINT,
        "concurrency_levels": concurrency_levels,
        "materials_count": len(materials),
        "materials": [m.name for m in materials],
        "total_requests": len(all_results),
        "summary_by_concurrency": summary_by_point,
        "finished_at": datetime.utcnow().isoformat() + "Z",
    }
    report_path = REPORTS_DIR / f"report_{args.mode}.json"
    report_path.write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"\nReport saved: {report_path}")
    print(f"Per-request log: {output_path}")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--mode", choices=["pilot", "full"], default="pilot")
    parser.add_argument("--base-url", default=DEFAULT_BASE_URL)
    parser.add_argument("--output", default=str(REPORTS_DIR / "runs.jsonl"))
    parser.add_argument(
        "--between-points-sleep",
        type=float,
        default=10.0,
        help="Пауза между concurrency-точками, чтобы дать API провайдеру восстановиться от 429.",
    )
    args = parser.parse_args()
    asyncio.run(main_async(args))


if __name__ == "__main__":
    main()
