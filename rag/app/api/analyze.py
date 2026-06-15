from __future__ import annotations

import difflib
import json
import logging
import re
import time

from fastapi import APIRouter, Depends, File, Form, HTTPException, UploadFile
from fastapi.responses import StreamingResponse

from app.api.ingest import _extract_text
from app.api.schemas import AnalyzeResponse, CitationResponse
from app.config import settings
from app.core.retrieval import HybridRetriever, SearchResult
from app.dependencies import get_llm, get_retriever, get_vector_repo
from app.llm.base import LLMProvider
from app.prompts.advertising import (
    AD_ANALYSIS_SUPPLEMENTARY_BLOCK,
    AD_ANALYSIS_SYSTEM_PROMPT,
    AD_ANALYSIS_USER_TEMPLATE,
    AD_CLASSIFY_SYSTEM_PROMPT,
    AD_CLASSIFY_USER_TEMPLATE,
    MANDATORY_CHECKS,
)
from app.storage.pgvector import VectorRepository

logger = logging.getLogger(__name__)
router = APIRouter(prefix="/analyze", tags=["analyze"])

MAX_AD_TEXT_LEN = 50_000
# Stage 1 видит начало + конец: рекламные маркеры (слово "РЕКЛАМА",
# номера лицензий, контакты, домен/призыв к действию) обычно в конце
# материала. Если брать только начало — нативная реклама с образовательной
# подачей классифицируется как informational и все нарушения теряются.
CLASSIFY_HEAD_LEN = 4_000
CLASSIFY_MID_LEN = 2_000
CLASSIFY_TAIL_LEN = 2_000
# Материалы короче этого порога классификатор видит целиком (не голова+хвост) —
# иначе теряется середина и длинные advertorial-статьи путаются с информационными.
CLASSIFY_FULL_LEN = 12_000

# Лимит размера загружаемого файла. Возвращается 413 при превышении.
# Должен соответствовать UI-подписи в frontend/pages/analyze/index.vue.
MAX_UPLOAD_BYTES = 10 * 1024 * 1024  # 10 МБ

# ─── Подбор НПА при выборе документов пользователем (см. план) ───
# Активны ТОЛЬКО когда пользователь явно выбрал документы. Пустой выбор →
# обычный путь (fetch_by_articles по всей базе), эти константы не задействованы.
NPA_CONTEXT_CHAR_BUDGET = 20_000   # общий символьный бюджет НПА-контекста
WHOLE_DOC_CHAR_BUDGET = 8_000      # не-статейный док ≤ этого → берём целиком (authoritative)
SCOPED_DOC_CHAR_CAP = 6_000        # кап на scoped-куски одного большого не-статейного дока
SCOPED_RETRIEVAL_TOP_K = 6         # сколько кусков тянуть из большого не-статейного дока
# Косинусные пороги (vector_cosine_ops, score в [0..1]); подбираются эмпирически.
SCOPED_RETRIEVAL_MIN_SCORE = 0.45  # кусок ниже порога — не берём (шум)
DOC_RELEVANCE_FLOOR = 0.45         # лучший кусок дока ниже — док нерелевантен материалу, пропускаем целиком


def _build_classify_snippet(ad_text: str) -> str:
    """Готовит сниппет для Stage 1.

    Короткие и средние материалы (≤ CLASSIFY_FULL_LEN) передаются ЦЕЛИКОМ —
    иначе классификатор видит только голову+хвост и теряет середину, из-за чего
    длинные advertorial-статьи ошибочно помечаются как информационные (нет
    рекламных сигналов в усечённом куске). Для очень длинных материалов берём
    голову + середину + хвост, чтобы покрыть и начало, и тело, и подвал (где
    обычно лицензия/контакты/«Реклама»).
    """
    if len(ad_text) <= CLASSIFY_FULL_LEN:
        return ad_text
    head = ad_text[:CLASSIFY_HEAD_LEN]
    mid_start = (len(ad_text) - CLASSIFY_MID_LEN) // 2
    middle = ad_text[mid_start:mid_start + CLASSIFY_MID_LEN]
    tail = ad_text[-CLASSIFY_TAIL_LEN:]
    return f"{head}\n\n[...]\n\n{middle}\n\n[...]\n\n{tail}"


# ───────────────────────────────────────────────────────────────────────────
# Snap fragment → точная подстрока ad_text.
#
# Проблема: LLM почти всегда копирует фразу, но нормализует мелочи — кавычки
# (« » “ ” → " "), тире (— – − → -), ё→е, регистр, схлопывает пробелы.
# Фронт ищет fragment как exact-match подстроку — не находит → нет подсветки.
#
# Решение: после генерации перезаписываем fragment в ту форму, в которой он
# реально присутствует в ad_text. Если не нашли совпадение даже после
# нормализации и fuzzy-fallback — оставляем как есть (карточка риска видна,
# подсветки не будет, что и сейчас в этом редком случае).
# ───────────────────────────────────────────────────────────────────────────
_DASH_CHARS = "—–−‑‒"
_QUOTE_CHARS = "«»“”„‟\"'`"


def _normalize_for_match(s: str) -> tuple[str, list[int]]:
    """Возвращает (нормализованную строку, mapping_norm_index → original_index).

    Нормализация: lower, ё→е, унификация тире и кавычек, схлопывание whitespace.
    Mapping нужен чтобы восстановить ИСХОДНУЮ подстроку из ad_text после поиска
    в нормализованной форме.
    """
    out_chars: list[str] = []
    pos_map: list[int] = []
    prev_space = False
    for i, ch in enumerate(s):
        c = ch.lower()
        if c == "ё":
            c = "е"
        elif c in _DASH_CHARS:
            c = "-"
        elif c in _QUOTE_CHARS:
            c = '"'
        if c.isspace() or c == " ":
            if prev_space:
                continue
            out_chars.append(" ")
            pos_map.append(i)
            prev_space = True
        else:
            out_chars.append(c)
            pos_map.append(i)
            prev_space = False
    return "".join(out_chars), pos_map


def _snap_fragment_to_ad_text(fragment: str, ad_text: str) -> str:
    """Снаппит fragment риска к точной подстроке ad_text.

    Возвращает: если найдено точное либо нормализованное совпадение —
    исходную подстроку из ad_text (буква в букву). Иначе — fuzzy-best
    подстрока. Иначе (полный промах) — оригинальный fragment.
    """
    if not fragment or not ad_text:
        return fragment
    # Маркер «нет в тексте» — модель сама обозначила что фрагмент не из материала.
    if "[отсутствует в материале]" in fragment.lower():
        return fragment

    # 1. Быстрый case-insensitive exact-match (90% случаев).
    idx = ad_text.lower().find(fragment.lower())
    if idx >= 0:
        return ad_text[idx : idx + len(fragment)]

    # 2. Нормализованный поиск с восстановлением по mapping.
    norm_text, text_map = _normalize_for_match(ad_text)
    norm_frag, _ = _normalize_for_match(fragment)
    if norm_frag:
        nidx = norm_text.find(norm_frag)
        if nidx >= 0:
            start = text_map[nidx]
            end_norm = nidx + len(norm_frag) - 1
            end = text_map[end_norm] + 1 if end_norm < len(text_map) else len(ad_text)
            return ad_text[start:end]

    # 3. Fuzzy: самая длинная общая подстрока, покрывающая ≥70% и не короче 10 симв.
    if norm_frag and norm_text:
        sm = difflib.SequenceMatcher(None, norm_text, norm_frag)
        match = sm.find_longest_match(0, len(norm_text), 0, len(norm_frag))
        if match.size >= max(int(len(norm_frag) * 0.7), 10):
            start = text_map[match.a]
            end_norm = match.a + match.size - 1
            end = text_map[end_norm] + 1 if end_norm < len(text_map) else len(ad_text)
            return ad_text[start:end].strip()

    # 4. Не нашли — оставляем оригинал.
    return fragment


def _snap_risks_to_ad_text(risks: list[dict], ad_text: str) -> list[dict]:
    """Применяет _snap_fragment_to_ad_text к каждому риску in-place + возвращает их."""
    for risk in risks:
        if not isinstance(risk, dict):
            continue
        snapped = _snap_fragment_to_ad_text(risk.get("fragment", ""), ad_text)
        if snapped != risk.get("fragment"):
            risk["fragment"] = snapped
    return risks


# Контентный триггер проверки СК: тема имущества ребёнка может всплыть и в
# материале, классифицированном как informational (category=null), поэтому
# не привязываем её к категории — детектим по тексту.
_CHILD_ASSET_CHECK = (
    "[п. 3 ст. 60 СК РФ + ст. 37 ГК РФ] Ограничения распоряжения имуществом/"
    "средствами ребёнка регулируются Семейным кодексом (п. 3 ст. 60 СК со "
    "ссылкой на ст. 37 ГК), а не только Гражданским кодексом. Указание "
    "исключительно на Гражданский кодекс — неточность правовой основы."
)
_CHILD_RE = re.compile(r"реб[её]нк|детск", re.IGNORECASE)
_CHILD_ASSET_RE = re.compile(r"имуществ|распоряж|средства|опек|гражданск", re.IGNORECASE)


def _augment_checklist(result: dict, ad_text: str) -> None:
    """Подмешивает курируемые обязательные проверки в checklist (in-place).

    Источник — захардкоженные ссылки (MANDATORY_CHECKS по категории +
    контентный триггер СК), а не память модели → номера статей не выдумываются.
    Дедуп по первому токену-ссылке `[...]`, чтобы не дублировать уже выданное.
    """
    checklist: list[str] = result.get("checklist") or []
    additions: list[str] = list(MANDATORY_CHECKS.get(result.get("category") or "", []))
    if _CHILD_RE.search(ad_text) and _CHILD_ASSET_RE.search(ad_text):
        additions.append(_CHILD_ASSET_CHECK)

    existing_refs = {item.split("]", 1)[0] for item in checklist if "]" in item}
    for item in additions:
        ref = item.split("]", 1)[0]
        if ref not in existing_refs:
            checklist.append(item)
            existing_refs.add(ref)
    result["checklist"] = checklist


async def _classify_ad(llm: LLMProvider, ad_text: str) -> dict:
    """Phase 1: detect ad category, target articles, checklist, and search queries."""
    snippet = _build_classify_snippet(ad_text)
    user_msg = AD_CLASSIFY_USER_TEMPLATE.format(ad_snippet=snippet)
    try:
        raw = await llm.complete(system=AD_CLASSIFY_SYSTEM_PROMPT, user=user_msg)
        logger.info("[CLASSIFY] LLM raw output:\n%s", raw)

        result = _parse_json(raw)

        # Validate and sanitize target_articles
        articles = result.get("target_articles", [])
        valid_articles: list[dict] = []
        for a in articles:
            if not (isinstance(a, dict) and "law" in a and "article" in a):
                continue
            law = re.sub(r"[^\d]", "", str(a["law"]))
            article = re.sub(r"[^\d.]", "", str(a["article"]))
            if law and article:
                valid_articles.append({"law": law, "article": article})

        # Always include st. 5 FZ-38 (universal advertising requirements)
        if not any(a["law"] == "38" and a["article"] == "5" for a in valid_articles):
            valid_articles.append({"law": "38", "article": "5"})

        result["target_articles"] = valid_articles

        # Нормализуем None на безопасные дефолты — иначе .join() / .get() с дефолтом
        # будут получать None и ломаться (LLM может вернуть ключ со значением null).
        if not isinstance(result.get("applicable_laws"), list):
            result["applicable_laws"] = ["ФЗ-38"]
        if not isinstance(result.get("checklist"), list):
            result["checklist"] = []
        if not isinstance(result.get("search_queries"), list):
            result["search_queries"] = []
        if not isinstance(result.get("object_identifiers"), list):
            result["object_identifiers"] = []
        if not isinstance(result.get("material_kind"), str):
            result["material_kind"] = "informational"
        if not isinstance(result.get("found_attributes"), dict):
            result["found_attributes"] = {}

        # Подмешиваем курируемые обязательные проверки (5609-У, ст.51, СК).
        _augment_checklist(result, ad_text)

        if result.get("search_queries") or result.get("checklist"):
            logger.info(
                "[CLASSIFY] material_kind=%r category=%r articles=%s checklist_items=%d",
                result.get("material_kind"),
                result.get("category"),
                valid_articles,
                len(result.get("checklist", [])),
            )
            return result

    except Exception as exc:
        logger.warning("Ad classification failed: %s", exc)

    # Fallback: безопасный набор, проверяющий только формулировки по ст. 5 ФЗ-38.
    # Не выдумываем категорию или specific-объект — пусть Stage 2 работает только
    # с универсальными правилами.
    return {
        "material_kind": "informational",
        "category": None,
        "object_identifiers": [],
        "applicable_laws": ["ФЗ-38"],
        "target_articles": [{"law": "38", "article": "5"}],
        "checklist": [
            "[ч. 3 ст. 5 ФЗ-38] Отсутствуют гарантии результата (доходности, излечения, эффективности)",
            "[ч. 3 ст. 5 ФЗ-38] Отсутствуют абсолютные характеристики без подтверждения (лучший, №1)",
            "[ч. 3 ст. 5 ФЗ-38] Сравнения с конкурентами имеют подтверждение",
            "[ч. 7 ст. 5 ФЗ-38] Раскрыты все существенные условия",
        ],
        "search_queries": [
            ad_text[:500] + "\n\nтребования к рекламе закон о рекламе ненадлежащая реклама",
        ],
    }


def _normalize_extracted_text(text: str) -> str:
    """Чистит soft-wrap'ы PDF и навязывает структуру абзацев.

    Шаги:
      1) убираем мягкий перенос: <слово>-\\n<слово>  → <слово><слово>
      2) защищаем абзацные разделители (≥2 newline)
      3) одиночный \\n внутри абзаца склеиваем пробелом
      4) схлопываем повторные пробелы
      5) fallback-эвристика: если результат — один большой кусок (>500 симв),
         бьём его по предложениям, группируя ~280 симв на абзац.
    """
    if not text:
        return text
    # 1) hyphenation: «слово-\nслово» (включая «-­\n», soft-hyphen U+00AD)
    text = re.sub(r"([\wа-яА-ЯёЁ])[­-]\n([\wа-яА-ЯёЁ])", r"\1\2", text)
    # 2-4) собираем абзацы
    paragraphs = re.split(r"\n\s*\n", text)
    cleaned: list[str] = []
    for p in paragraphs:
        joined = re.sub(r"[ \t]*\n[ \t]*", " ", p)
        joined = re.sub(r"[ \t]{2,}", " ", joined).strip()
        if joined:
            cleaned.append(joined)
    result = "\n\n".join(cleaned)

    # 5) Fallback: если разделителей нет / их мало, а текст длинный — режем по предложениям.
    if len(cleaned) <= 1 and len(result) > 500:
        result = _split_by_sentences(result, target_chars=280)
    return result


def _split_by_sentences(text: str, target_chars: int = 280) -> str:
    """Режет монолитный текст на абзацы по границам предложений
    (точка/восклицание/вопрос + пробел + заглавная буква).
    Группирует ~target_chars символов в один абзац."""
    sentences = re.split(r"(?<=[.!?])\s+(?=[«\"А-ЯЁA-Z])", text)
    if len(sentences) <= 2:
        return text
    chunks: list[str] = []
    buf: list[str] = []
    cur = 0
    for s in sentences:
        buf.append(s)
        cur += len(s) + 1
        if cur >= target_chars:
            chunks.append(" ".join(buf))
            buf, cur = [], 0
    if buf:
        chunks.append(" ".join(buf))
    return "\n\n".join(chunks)


def _extract_pdf_paragraphs(content: bytes) -> str:
    """PDF-экстракция в block-режиме: PyMuPDF группирует текст по визуальным
    блокам (абзацам/заголовкам), не по строкам. Это сохраняет логику абзацев,
    тогда как `page.get_text()` без аргумента склеивает всё через \\n на каждой
    строке и теряет структуру.
    """
    import fitz

    doc = fitz.open(stream=content, filetype="pdf")
    paragraphs: list[str] = []
    for page in doc:
        for block in page.get_text("blocks"):
            # block: (x0, y0, x1, y1, text, block_no, block_type)
            if len(block) >= 7 and block[6] != 0:
                continue  # пропускаем не-текстовые блоки (изображения)
            text = (block[4] if len(block) > 4 else "") or ""
            text = text.strip()
            if text:
                paragraphs.append(text)
    return "\n\n".join(paragraphs)


async def _resolve_ad_text(
    text: str | None, file: UploadFile | None,
) -> str:
    if file is not None:
        content = await file.read()
        if len(content) > MAX_UPLOAD_BYTES:
            mb = MAX_UPLOAD_BYTES // (1024 * 1024)
            raise HTTPException(
                status_code=413,
                detail=f"Файл слишком большой. Максимум {mb} МБ.",
            )
        filename = file.filename or "upload.txt"
        if filename.lower().endswith(".pdf"):
            extracted = _extract_pdf_paragraphs(content)
        else:
            extracted = _extract_text(content, filename)
        if not extracted.strip():
            raise HTTPException(status_code=422, detail="Could not extract text from file")
        return _normalize_extracted_text(extracted)
    if text:
        return text
    raise HTTPException(status_code=422, detail="Provide either 'text' or 'file'")


def _reconstruct_article(chunks: list[SearchResult]) -> str:
    """Склеивает чанки ОДНОЙ статьи обратно в непрерывный текст.

    Chunker дробит длинные статьи по пунктам для качества retrieval и при этом:
      1) префиксит continuation-чанкам строку-заголовок "Статья N..." (chunking.py),
      2) при сверхдлинном пункте дробит его SimpleChunker'ом с overlap=200.
    Эта функция убирает оба артефакта: срезает повторный заголовок и
    de-overlap дедупит стык. Порядок чанков уже верный (fetch_by_articles
    ORDER BY chunk_index), но если есть meta.chunk_index_in_article у всех —
    досортируем для надёжности. Ничего не теряем — конкатенируем всё.
    """
    if not chunks:
        return ""
    if all(isinstance(c.meta.get("chunk_index_in_article"), int) for c in chunks):
        chunks = sorted(chunks, key=lambda c: c.meta["chunk_index_in_article"])

    first_content = chunks[0].content
    # header_line — первая непустая строка первого чанка ("Статья N. ...")
    header_line = ""
    for line in first_content.splitlines():
        if line.strip():
            header_line = line.strip()
            break

    result = first_content
    for c in chunks[1:]:
        body = c.content.lstrip()
        # 1) Срезаем искусственно добавленный заголовок статьи
        if header_line and body.startswith(header_line):
            body = body[len(header_line):].lstrip("\n \t")
        # 2) De-overlap: ищем макс. пересечение хвоста result с началом body
        if body and result:
            max_k = min(300, len(body), len(result))
            for k in range(max_k, 19, -1):
                if result[-k:] == body[:k]:
                    body = body[k:]
                    break
        body = body.strip()
        if body:
            result += "\n\n" + body
    return result


# Какие части статьи оставлять в КОНТЕКСТЕ для LLM (экономия токенов).
# ст.5 ФЗ-38 — 12 частей, но для проверки рекламных формулировок нужны только
# ч.1 (добросовестность), ч.2 (недобросовестная), ч.3 (недостоверная) и
# ч.7 (существенное умолчание). ч.4-6, 8-12 (иноагенты, дорожные знаки,
# реклама в учебниках и т.п.) — нерелевантный балласт ~6k токенов на вызов.
# Затрагивает ТОЛЬКО контекст для LLM; карточки-цитаты строятся отдельно
# (_build_all_citations) и остаются полными.
_TRIM_ARTICLE_PARTS: dict[tuple[str, str], set[str]] = {
    ("38", "5"): {"1", "2", "3", "7"},
}


def _trim_article_text(law: str, article: str, text: str) -> str:
    keep = _TRIM_ARTICLE_PARTS.get((law, (article or "").rstrip(".")))
    if not keep:
        return text
    # Режем по top-level частям "N. " в начале строки; преамбулу (заголовок) храним.
    segments = re.split(r"(?m)^(?=\d+\.\s)", text)
    out = [segments[0].rstrip()]
    for seg in segments[1:]:
        m = re.match(r"(\d+)\.\s", seg)
        if m and m.group(1) in keep:
            out.append(seg.rstrip())
    trimmed = "\n".join(p for p in out if p).strip()
    return trimmed or text


def _build_structured_context(mandatory: list[SearchResult]) -> str:
    """Build context section from mandatory (direct lookup) chunks.

    Чанки группируются по (law, article) и склеиваются `_reconstruct_article`
    в непрерывную статью — LLM видит статью целиком, без повторов заголовка.
    """
    groups: dict[tuple[str, str], list[SearchResult]] = {}
    order: list[tuple[str, str]] = []
    for r in mandatory:
        key = (r.meta.get("law", ""), r.meta.get("article", ""))
        if key not in groups:
            groups[key] = []
            order.append(key)
        groups[key].append(r)

    parts: list[str] = []
    for i, key in enumerate(order, 1):
        law, article = key
        chunks = groups[key]
        header = f"[{i}] {law}" + (f", ст. {article}" if article else "")
        body = _trim_article_text(law, article, _reconstruct_article(chunks))
        parts.append(f"{header}\n{body}")

    return "\n\n---\n\n".join(parts) if parts else "(нет)"


async def _fetch_missing_for_risks(
    repo: VectorRepository,
    risks: list[dict],
    already: list[SearchResult],
    document_ids: list[str] | None = None,
) -> list[SearchResult]:
    """Догружает из БД статьи, на которые ссылаются риски, но которых нет в already.

    Stage 2 может зафлагать норму, которую Stage 1 не запросил. Без догрузки фильтр
    в _build_all_citations найдёт 0 источников при непустом списке рисков. Этот
    хелпер закрывает разрыв. Использует multi-parser — догружаем ВСЕ упомянутые
    в риске статьи, а не только первую (риск может ссылаться на несколько норм).

    document_ids — при активном выборе НПА догрузка тоже скоупится по выбранным
    документам, иначе Stage 2 протащил бы статью из невыбранного дока в обход whitelist.
    """
    if not risks:
        return []
    have_keys: set[tuple[str, str]] = {
        _chunk_law_article_key(r.meta) for r in already
    }
    needed: set[tuple[str, str]] = set()
    for risk in risks:
        if not isinstance(risk, dict):
            continue
        for parsed in _parse_law_references_all(risk.get("law_reference", "")):
            if parsed not in have_keys:
                needed.add(parsed)
    if not needed:
        return []
    target_articles = [{"law": law, "article": article} for (law, article) in needed]
    extra = await repo.fetch_by_articles(target_articles, document_ids=document_ids)
    logger.info(
        "[ANALYZE] refetched %d articles for risks: %s",
        len({(r.meta.get("law"), r.meta.get("article")) for r in extra}),
        sorted(needed),
    )
    return extra


def _parse_law_reference_segment(segment: str) -> tuple[str | None, str | None]:
    """Парсит один сегмент строки в (law_num, article_num). Любая часть может быть None.

    Принимает формы: "ч. 3 ст. 5 ФЗ-38", "ст. 51 ФЗ-156", "ст. 28.1 ФЗ-38",
    "ст. 5 38-ФЗ", "ст. 28" (без ФЗ → law=None), "ФЗ-38" (без ст. → article=None).

    Важно: форма `NN-ФЗ` требует именно дефис (без пробела). Иначе паттерн
    жадно ловит номер статьи из строк вида "ст. 28 ФЗ-38" → law="28" вместо 38.
    """
    if not segment:
        return (None, None)
    # LLM часто пишет "ФЗ‑38" с юникод-дефисом/тире (U+2010..U+2014, U+2212), а не
    # ASCII '-'. Без нормализации law-regex не находит номер закона → ссылка не
    # парсится → пустой referenced в _build_all_citations → fallback вываливает ВСЕ
    # загруженные статьи (6 цитат на 2 риска). Приводим тире к ASCII '-'.
    segment = re.sub(r"[‐‑‒–—−]", "-", segment)
    article_m = re.search(r"ст\.?\s*(\d+(?:[.\-]\d+)?)", segment, re.IGNORECASE)
    law_m = re.search(r"ФЗ[-\s№]*(\d+)|(\d+)-ФЗ", segment, re.IGNORECASE)
    article = re.sub(r"[^\d]", "", article_m.group(1)) if article_m else None
    law = (law_m.group(1) or law_m.group(2)) if law_m else None
    return (law or None, article or None)


def _parse_law_references_all(ref: str) -> list[tuple[str, str]]:
    """Парсит ВСЕ (law, article) пары из строки риск-references.

    Стратегия: split по `,` и `;` → для каждого segment'а вытаскиваем (law, article).
    Если в сегменте нет ФЗ-номера, наследуем последний явно указанный — это покрывает
    кейсы "ст. 5, 28 ФЗ-38" → [(38, 5), (38, 28)]. Если в сегменте нет статьи —
    skip (одинокий "ФЗ-38" без статьи нам бесполезен).
    """
    if not ref:
        return []
    segments = re.split(r"[,;]", ref)
    parsed_segments = [_parse_law_reference_segment(s) for s in segments]

    # Forward pass: для сегментов без law — берём предыдущий явно указанный
    last_law: str | None = None
    for i, (law, article) in enumerate(parsed_segments):
        if law:
            last_law = law
        elif last_law:
            parsed_segments[i] = (last_law, article)

    # Backward pass: для сегментов в начале (где предыдущего law не было) —
    # берём следующий явно указанный. Покрывает "ст. 5 и ст. 28 ФЗ-38" если LLM
    # пишет статью раньше закона.
    next_law: str | None = None
    for i in range(len(parsed_segments) - 1, -1, -1):
        law, article = parsed_segments[i]
        if law:
            next_law = law
        elif next_law:
            parsed_segments[i] = (next_law, article)

    seen: set[tuple[str, str]] = set()
    result: list[tuple[str, str]] = []
    for law, article in parsed_segments:
        if law and article and (law, article) not in seen:
            seen.add((law, article))
            result.append((law, article))
    return result


def _parse_law_reference(ref: str) -> tuple[str, str] | None:
    """Backward-compat обёртка: возвращает первый результат из multi-parser."""
    refs = _parse_law_references_all(ref)
    return refs[0] if refs else None


def _chunk_law_article_key(meta: dict) -> tuple[str, str]:
    """Нормализует meta {law, article} в (law_num, article_num) для сравнения с ссылками рисков.

    meta.law имеет вид "ФЗ 38 ФЗ 13 03 2006" → берём первое число с разумным
    диапазоном (1-999). meta.article вида "29." или "275-" → только цифры.
    """
    law_str = str(meta.get("law", ""))
    article_str = str(meta.get("article", ""))
    # Первое число из meta.law, отбрасывая годы и даты (>1000).
    law_num = ""
    for m in re.finditer(r"\d+", law_str):
        n = m.group(0)
        if 1 <= int(n) <= 999:
            law_num = n
            break
    article_num = re.sub(r"[^\d]", "", article_str)
    return (law_num, article_num)


def _flat_doc_referenced(label: str, risk_blob: str) -> bool:
    """True, если не-статейный источник реально упомянут в тексте рисков.

    Матчим по коду-идентификатору документа (напр. «5609-у», «590-п») либо по
    значимому слову названия. Нужно, потому что LLM ссылается на такие документы
    прозой («Указание … п.X»), а `_parse_law_references_all` ловит только «ст. N».
    Источник, который модель не упомянула, в цитаты не попадает → шум не течёт.
    """
    lab = (label or "").lower()
    if not lab or not risk_blob:
        return False
    codes = [c for c in re.findall(r"\d{2,}[-/]?[а-яёa-z]{0,4}", lab) if len(c) >= 3]
    if any(code in risk_blob for code in codes):
        return True
    return any(w in risk_blob for w in re.findall(r"[а-яёa-z]{6,}", lab))


def _build_all_citations(
    mandatory: list[SearchResult],
    risks: list[dict] | None = None,
) -> list[CitationResponse]:
    """Build citation list — ОДИН источник = ОДНА статья / ОДИН не-статейный документ.

    Статейные чанки группируются по (law_num, article_num) и склеиваются
    `_reconstruct_article`; фильтр оставляет только статьи, на которые реально
    ссылаются риски. Не-статейные (flat) чанки группируются по document_id и
    включаются ТОЛЬКО если документ реально упомянут в риске (см. _flat_doc_referenced).
    """
    referenced: set[tuple[str, str]] = set()
    risk_blob_parts: list[str] = []
    for risk in risks or []:
        if not isinstance(risk, dict):
            continue
        for parsed in _parse_law_references_all(risk.get("law_reference", "")):
            referenced.add(parsed)
        risk_blob_parts.append(
            (str(risk.get("law_reference", "")) + " " + str(risk.get("description", ""))).lower()
        )
    risk_blob = " ".join(risk_blob_parts)

    # Разделяем на статейные (есть номер статьи) и не-статейные (flat).
    art_groups: dict[tuple[str, str], list[SearchResult]] = {}
    art_order: list[tuple[str, str]] = []
    flat_groups: dict[str, list[SearchResult]] = {}
    flat_order: list[str] = []
    for r in mandatory:
        k = _chunk_law_article_key(r.meta)
        if k[1]:  # есть номер статьи → статейный источник
            if k not in art_groups:
                art_groups[k] = []
                art_order.append(k)
            art_groups[k].append(r)
        else:  # не-статейный → группируем по документу
            if r.document_id not in flat_groups:
                flat_groups[r.document_id] = []
                flat_order.append(r.document_id)
            flat_groups[r.document_id].append(r)

    def _make(chunks: list[SearchResult]) -> CitationResponse:
        first = chunks[0]
        return CitationResponse(
            chunk_id=first.chunk_id,
            document_id=first.document_id,
            content=_reconstruct_article(chunks),
            retrieval_score=max(c.score for c in chunks),
            meta=first.meta,
        )

    # Статейные: только реально упомянутые в рисках.
    article_cites: list[CitationResponse] = []
    if referenced:
        article_cites = [_make(art_groups[k]) for k in art_order if k in referenced]
    # Fallback «показать все загруженные статьи» — ТОЛЬКО когда риски есть, но их
    # law_reference не распарсился (битая ссылка): лучше показать контекст, чем ноль
    # источников. При ОТСУТСТВИИ рисков (нарушений нет) источников быть не должно —
    # иначе всегда показывается ст. 5 ФЗ-38 (она всегда грузится как обязательный
    # контекст в _classify_ad), хотя её никто не нарушил.
    if not article_cites and risks:
        article_cites = [_make(art_groups[k]) for k in art_order]

    # Не-статейные: только если документ реально упомянут в риске.
    flat_cites = [
        _make(flat_groups[d]) for d in flat_order
        if _flat_doc_referenced(flat_groups[d][0].meta.get("law", ""), risk_blob)
    ]

    return article_cites + flat_cites


def _parse_document_ids(raw: str | None) -> list[str]:
    """CSV из UUID выбранных пользователем документов → список. Пусто = выбора нет (все доки)."""
    if not raw:
        return []
    return [s.strip() for s in raw.split(",") if s.strip()]


def _scoped_query(classification: dict, ad_text: str) -> str:
    """Компактный запрос для семантического поиска внутри выбранных доков.

    Берём search_queries классификатора (они про реальные claim'ы рекламы);
    fallback — начало текста. НЕ эмбеддим весь 50k-материал.
    """
    queries = classification.get("search_queries") or []
    q = " ".join(str(x) for x in queries if x).strip()
    return q or ad_text[:500]


def _build_supplementary_context(chunks: list[SearchResult]) -> str:
    """Hedged-контекст из семантически найденных кусков — группируем по документу,
    помечаем заголовком (meta.law = title после ingest)."""
    groups: dict[str, list[SearchResult]] = {}
    order: list[str] = []
    for c in chunks:
        if c.document_id not in groups:
            groups[c.document_id] = []
            order.append(c.document_id)
        groups[c.document_id].append(c)
    parts: list[str] = []
    for i, doc_id in enumerate(order, 1):
        cs = groups[doc_id]
        label = cs[0].meta.get("law") or cs[0].meta.get("title") or "Документ"
        body = "\n\n".join(c.content for c in cs)
        parts.append(f"[Д{i}] {label}\n{body}")
    return "\n\n---\n\n".join(parts)


async def _gather_mandatory(
    repo: VectorRepository,
    retriever: HybridRetriever,
    classification: dict,
    ad_text: str,
    document_ids: list[str],
) -> tuple[list[SearchResult], list[SearchResult], list[str]]:
    """Собирает НПА-контекст для Stage 2. Возвращает (authoritative, supplementary, notices):

      - authoritative — точный контекст: статьи по номеру (Путь A) + маленькие
        выбранные не-статейные доки целиком; идёт в mandatory_context как авторитет;
      - supplementary — семантически найденные куски больших не-статейных доков;
        идут в отдельную hedged-секцию;
      - notices — мягкие уведомления для UI (напр. док пропущен как нерелевантный).

    ИНВАРИАНТ: при пустом document_ids — это сегодняшний fetch_by_articles, а
    supplementary/notices пусты → обычный анализ не меняется.
    """
    target_articles = classification.get("target_articles", [])
    if not document_ids:
        return await repo.fetch_by_articles(target_articles), [], []

    structures = await repo.get_documents_structure(document_ids)
    article_ids = [d for d in document_ids if structures.get(d, {}).get("has_articles")]
    flat_ids = [d for d in document_ids if d in structures and not structures[d]["has_articles"]]

    # Путь A — статьи по номеру, только из выбранных статейных доков.
    authoritative: list[SearchResult] = (
        await repo.fetch_by_articles(target_articles, document_ids=article_ids)
        if article_ids else []
    )
    supplementary: list[SearchResult] = []
    notices: list[str] = []

    used = sum(len(c.content) for c in authoritative)
    query = _scoped_query(classification, ad_text)

    # Путь B — не-статейные доки. Сначала маленькие (целиком, влезает больше),
    # затем большие (scoped-поиск с гейтом релевантности).
    for doc_id in sorted(flat_ids, key=lambda d: structures[d]["total_chars"]):
        info = structures[doc_id]
        title = info.get("title") or "документ"
        remaining = NPA_CONTEXT_CHAR_BUDGET - used - sum(len(c.content) for c in supplementary)
        if remaining <= 0:
            break
        if info["total_chars"] <= WHOLE_DOC_CHAR_BUDGET and info["total_chars"] <= remaining:
            chunks = await repo.fetch_document_chunks([doc_id])
            authoritative.extend(chunks)
            used += sum(len(c.content) for c in chunks)
            continue
        # Большой не-статейный док → scoped семантический поиск + защита от шума.
        hits = await retriever.dense_scoped(query, SCOPED_RETRIEVAL_TOP_K, [doc_id])
        top_score = hits[0].score if hits else 0.0
        if top_score < DOC_RELEVANCE_FLOOR:
            notices.append(f"Документ «{title}» не относится к материалу — пропущен")
            logger.info("[ANALYZE] doc %r skipped: relevance %.3f < floor %.2f",
                        title, top_score, DOC_RELEVANCE_FLOOR)
            continue
        budget = min(remaining, SCOPED_DOC_CHAR_CAP)
        for h in hits:
            if h.score < SCOPED_RETRIEVAL_MIN_SCORE or len(h.content) > budget:
                break
            supplementary.append(h)
            budget -= len(h.content)
    return authoritative, supplementary, notices


@router.post("", response_model=AnalyzeResponse)
async def analyze(
    text: str | None = Form(default=None),
    file: UploadFile | None = File(default=None),
    top_k: int = Form(default=5),
    document_ids: str = Form(default=""),
    retriever: HybridRetriever = Depends(get_retriever),
    repo: VectorRepository = Depends(get_vector_repo),
    llm: LLMProvider = Depends(get_llm),
) -> AnalyzeResponse:
    logger.info("analyze_started", extra={"top_k": top_k, "has_file": file is not None, "stream": False})
    ad_text = await _resolve_ad_text(text, file)
    if len(ad_text) > MAX_AD_TEXT_LEN:
        ad_text = ad_text[:MAX_AD_TEXT_LEN]

    selected_doc_ids = _parse_document_ids(document_ids)
    classification = await _classify_ad(llm, ad_text)

    mandatory, supplementary, _notices = await _gather_mandatory(
        repo, retriever, classification, ad_text, selected_doc_ids
    )
    mandatory_ctx = _build_structured_context(mandatory)

    checklist_str = _format_checklist(classification.get("checklist", []))
    user_msg = AD_ANALYSIS_USER_TEMPLATE.format(
        material_kind=classification.get("material_kind", "не определён"),
        category=classification.get("category") or "не применимо",
        object_identifiers=_format_object_identifiers(classification.get("object_identifiers", [])),
        found_attributes=_format_found_attributes(classification.get("found_attributes", {})),
        applicable_laws=", ".join(classification.get("applicable_laws", ["ФЗ-38"])),
        checklist=checklist_str,
        ad_text=ad_text,
        mandatory_context=mandatory_ctx,
    )
    # Hedged-блок добавляется ТОЛЬКО при наличии supplementary → при пустом
    # выборе документов промпт байт-в-байт прежний (инвариант H4).
    if supplementary:
        user_msg += AD_ANALYSIS_SUPPLEMENTARY_BLOCK.format(
            supplementary_context=_build_supplementary_context(supplementary)
        )

    logger.info(
        "[ANALYZE] material_kind=%s category=%s mandatory_articles=%d",
        classification.get("material_kind"),
        classification.get("category"),
        len({(r.meta.get("law"), r.meta.get("article")) for r in mandatory}),
    )

    parsed, raw = await _analyze_stage2(llm, AD_ANALYSIS_SYSTEM_PROMPT, user_msg)
    logger.info("[ANALYZE] LLM raw output:\n%s", raw)

    risks = parsed.get("risks", [])
    # Снаппим fragment каждого риска к точной подстроке ad_text — чтобы фронт
    # мог подсветить (он использует exact-match). LLM нормализует кавычки/тире/
    # пробелы — после snap-а fragment гарантированно есть в тексте буква в букву.
    _snap_risks_to_ad_text(risks, ad_text)
    logger.info(
        "analyze_completed",
        extra={
            "overall": parsed.get("overall_risk_level"),
            "risks_count": len(risks),
            "category": classification.get("category"),
        },
    )

    # Догружаем статьи, упомянутые в рисках, но отсутствующие в mandatory.
    extra_chunks = await _fetch_missing_for_risks(repo, risks, mandatory, document_ids=selected_doc_ids)
    full_mandatory = list(mandatory) + extra_chunks

    return AnalyzeResponse(
        risks=risks,
        summary=parsed.get("summary", raw),
        overall_risk_level=parsed.get("overall_risk_level", "unknown"),
        citations=_build_all_citations(full_mandatory + supplementary, risks),
    )


@router.post("/stream")
async def analyze_stream(
    text: str | None = Form(default=None),
    file: UploadFile | None = File(default=None),
    top_k: int = Form(default=5),
    document_ids: str = Form(default=""),
    retriever: HybridRetriever = Depends(get_retriever),
    repo: VectorRepository = Depends(get_vector_repo),
    llm: LLMProvider = Depends(get_llm),
) -> StreamingResponse:
    logger.info("analyze_started", extra={"top_k": top_k, "has_file": file is not None, "stream": True})
    ad_text = await _resolve_ad_text(text, file)
    if len(ad_text) > MAX_AD_TEXT_LEN:
        ad_text = ad_text[:MAX_AD_TEXT_LEN]
    selected_doc_ids = _parse_document_ids(document_ids)

    async def generate():
        # Таймер для эксперимента H3: middleware обрезает время на возврате
        # Response, не на закрытии стрима, поэтому замеряем явно внутри generate.
        _t0 = time.perf_counter()

        def _event(payload: dict) -> str:
            return f"data: {json.dumps(payload, ensure_ascii=False)}\n\n"

        # Извлечённый текст материала — фронт использует для inline-подсветки фрагментов риска
        yield _event({"type": "ad_text", "text": ad_text})

        yield _event({"type": "thinking", "text": "Определяю категорию и применимые нормы..."})

        classification = await _classify_ad(llm, ad_text)
        thinking_label = _humanize_classification(classification)
        yield _event({"type": "thinking", "text": f"{thinking_label}. Загружаю нормативные акты..."})

        mandatory, supplementary, notices = await _gather_mandatory(
            repo, retriever, classification, ad_text, selected_doc_ids
        )
        for note in notices:
            yield _event({"type": "thinking", "text": note})
        total = len({(r.meta.get("law", ""), r.meta.get("article", "")) for r in mandatory})
        yield _event({"type": "thinking", "text": f"Загружено {total} статей. Анализирую на соответствие..."})

        mandatory_ctx = _build_structured_context(mandatory)
        logger.info(
            "[ANALYZE] material_kind=%s category=%s mandatory_articles=%d",
            classification.get("material_kind"),
            classification.get("category"),
            total,
        )

        checklist_str = _format_checklist(classification.get("checklist", []))
        user_msg = AD_ANALYSIS_USER_TEMPLATE.format(
            material_kind=classification.get("material_kind", "не определён"),
            category=classification.get("category") or "не применимо",
            object_identifiers=_format_object_identifiers(classification.get("object_identifiers", [])),
            found_attributes=_format_found_attributes(classification.get("found_attributes", {})),
            applicable_laws=", ".join(classification.get("applicable_laws", ["ФЗ-38"])),
            checklist=checklist_str,
            ad_text=ad_text,
            mandatory_context=mandatory_ctx,
        )
        if supplementary:
            user_msg += AD_ANALYSIS_SUPPLEMENTARY_BLOCK.format(
                supplementary_context=_build_supplementary_context(supplementary)
            )

        # Per-risk streaming: каждый завершённый объект из массива risks летит
        # на фронт как отдельное `risk`-событие, юзер видит карточки появляющимися
        # по одной (UX-задержка до первого риска ~5-8 сек вместо 15-25 сек).
        risks: list[dict] = []
        summary = ""
        overall = "unknown"
        async for ev_type, payload in _analyze_stage2_stream(llm, AD_ANALYSIS_SYSTEM_PROMPT, user_msg):
            if ev_type == "risk":
                # Снап fragment'а к точной подстроке ad_text для надёжной подсветки.
                payload["fragment"] = _snap_fragment_to_ad_text(payload.get("fragment", ""), ad_text)
                risks.append(payload)
                yield _event({"type": "risk", "data": payload})
            elif ev_type == "done":
                summary = payload.get("summary", "") or ""
                overall = payload.get("overall_risk_level", "unknown") or "unknown"
                yield _event({"type": "result_meta", "summary": summary, "overall_risk_level": overall})

        logger.info(
            "analyze_completed",
            extra={
                "overall": overall,
                "risks_count": len(risks),
                "category": classification.get("category"),
                "material_kind": classification.get("material_kind"),
            },
        )

        # Backward-compat: финальный агрегированный result для оркестратора (он его
        # сохранит в БД). Фронт игнорит если уже видел `risk`-события.
        yield _event({"type": "result", "data": {
            "risks": risks,
            "summary": summary,
            "overall_risk_level": overall,
        }})

        # Догружаем статьи, упомянутые в рисках, но отсутствующие в выгруженных чанках.
        extra_chunks = await _fetch_missing_for_risks(repo, risks, mandatory, document_ids=selected_doc_ids)
        full_mandatory = list(mandatory) + extra_chunks

        citations_data = [c.model_dump() for c in _build_all_citations(full_mandatory + supplementary, risks)]
        yield _event({"type": "citations", "data": citations_data})
        yield "data: [DONE]\n\n"

        total_ms = int((time.perf_counter() - _t0) * 1000)
        logger.info("analyze_total_ms", extra={"total_ms": total_ms})

    return StreamingResponse(generate(), media_type="text/event-stream")


def _format_checklist(items: list[str]) -> str:
    if items:
        return "\n".join(f"- {item}" for item in items)
    return "- Общие требования ФЗ-38"


def _format_object_identifiers(items: list) -> str:
    """Format identifiers list for Stage 2 prompt — comma-joined or 'не указаны'."""
    if not items or not isinstance(items, list):
        return "не указаны (информационный/обзорный материал)"
    cleaned = [str(x).strip() for x in items if str(x).strip()]
    if not cleaned:
        return "не указаны (информационный/обзорный материал)"
    return ", ".join(cleaned)


# Человекочитаемые лейблы для атрибутов в Stage 2 user-template.
_ATTR_LABELS = {
    "license_number": "Номер лицензии",
    "company_name": "Наименование компании / УК",
    "company_address": "Юридический адрес",
    "company_phone": "Телефон",
    "company_website": "Сайт / домен",
    "rules_registration": "Регистрация правил ДУ (номер/дата)",
    "info_disclosure_address": "Адрес инфо-центра раскрытия",
    "advertising_label": "Пометка 'РЕКЛАМА'",
    "risk_disclaimer": "Оговорка о рисках / прошлых периодах",
}


def _format_found_attributes(attrs: dict) -> str:
    """Форматирует found_attributes в читаемый блок для Stage 2.

    Пишет ТОЛЬКО присутствующие (не-null) атрибуты, чтобы Stage 2 видел
    что уже найдено и не дублировал их в risks как "отсутствует". Если
    ничего не найдено — возвращает явное "(нет идентифицированных реквизитов)".
    """
    if not isinstance(attrs, dict) or not attrs:
        return "(нет идентифицированных реквизитов)"
    lines: list[str] = []
    for key, label in _ATTR_LABELS.items():
        val = attrs.get(key)
        if val and isinstance(val, str) and val.strip() and val.lower() != "null":
            lines.append(f"- {label}: {val.strip()}")
    if not lines:
        return "(нет идентифицированных реквизитов)"
    return "\n".join(lines)


# Человекочитаемые лейблы для UI thinking-стрима.
_MATERIAL_KIND_RU = {
    "commercial_advertising": "Реклама конкретного объекта",
    "informational": "Информационный/обзорный материал",
    "mixed": "Смешанный материал",
}

_CATEGORY_RU = {
    "alcohol": "алкоголь",
    "tobacco": "табак",
    "medicines": "лекарства",
    "bad": "БАД",
    "sports_nutrition": "спортивное питание",
    "medical_services": "медицинские услуги",
    "financial_services": "финансовые услуги",
    "securities": "ценные бумаги / ПИФ",
    "real_estate": "недвижимость",
    "gambling": "игорный бизнес",
    "child_products": "детские товары",
    "food": "пищевые продукты",
    "general_services": "услуги (общие)",
    "general_goods": "товары (общие)",
    "other": "иная категория",
}


def _humanize_classification(classification: dict) -> str:
    """Build human-readable classification label for UI thinking events.

    Examples:
      - "Информационный/обзорный материал"
      - "Реклама конкретного объекта (финансовые услуги)"
    """
    kind = classification.get("material_kind") or ""
    category = classification.get("category")
    kind_label = _MATERIAL_KIND_RU.get(kind, "Материал не классифицирован")
    if category and isinstance(category, str):
        cat_label = _CATEGORY_RU.get(category, category)
        return f"{kind_label} ({cat_label})"
    return kind_label


def _parse_json(raw: str) -> dict:
    """Try to parse LLM output as JSON, handling markdown code blocks.

    Если стандартный парсинг упал (GigaChat изредка эмитит лишний `\\"`
    посреди string-полей), пробуем восстановить структуру вручную через
    `_recover_analysis()` — анализ модели уже сделан, незачем ретраить.

    Recovery-ветви (bracket_slice + regex-recovery) обёрнуты под флаг
    settings.analyze_recovery_enabled (см. config). При false остаётся
    только стандартный json.loads — это baseline для эксперимента H1.
    Каждый исход парсинга логируется как `parse_event` с полем
    parse_path ∈ {json_loads_ok, bracket_slice_ok, regex_recovery_ok,
    total_failure}.
    """
    text = raw.strip()
    if text.startswith("```"):
        lines = text.split("\n", 1)
        text = lines[1] if len(lines) > 1 else text
        if text.endswith("```"):
            text = text[:-3]
        text = text.strip()

    try:
        result = json.loads(text)
        logger.info("parse_event", extra={"parse_path": "json_loads_ok"})
        return result
    except json.JSONDecodeError:
        pass

    if not settings.analyze_recovery_enabled:
        logger.info("parse_event", extra={"parse_path": "total_failure"})
        return {}

    # Recovery шаг 1: попытка извлечь содержимое между первой и последней
    # фигурной скобкой. Помогает, когда модель добавила лишние комментарии
    # до или после json.
    start = text.find("{")
    end = text.rfind("}")
    if start != -1 and end != -1 and end > start:
        try:
            result = json.loads(text[start:end + 1])
            logger.info("parse_event", extra={"parse_path": "bracket_slice_ok"})
            return result
        except json.JSONDecodeError:
            pass

    # Recovery шаг 2: regex-парсер по структуре риска. Толерантен к
    # лишним `\"` внутри строковых значений.
    recovered = _recover_analysis(text)
    if recovered:
        logger.warning(
            "[PARSE] standard JSON failed, recovered %d risks from malformed output",
            len(recovered.get("risks", [])),
        )
        logger.info("parse_event", extra={"parse_path": "regex_recovery_ok"})
        return recovered

    logger.warning(
        "[PARSE] failed to parse LLM JSON, raw_len=%d head=%r tail=%r",
        len(raw),
        raw[:200],
        raw[-200:],
    )
    logger.info("parse_event", extra={"parse_path": "total_failure"})
    return {}


_RISK_FIELDS = ("fragment", "law_reference", "risk_level", "description", "suggestion")


def _recover_analysis(text: str) -> dict:
    """Вытаскивает risks/summary/overall_risk_level из битого LLM-вывода.

    Стратегия: вместо парсинга всего объекта целиком, сканируем text и для
    каждого поля каждого риска вытаскиваем значение по паттерну
    `"field": "..."` с хвостовым закрывающим `"` перед `,` или `\\n`.
    Это толерантнее к лишним `\\"` внутри значения чем json.loads.
    """
    risks: list[dict] = []
    # Бьём text на блоки по `"fragment":` — каждое появление = новый риск.
    parts = re.split(r'"fragment"\s*:\s*', text)[1:]
    for part in parts:
        risk: dict = {}
        # fragment — первое поле, его значение в начале текущего part.
        frag = _extract_string_value(part)
        if not frag:
            continue
        risk["fragment"] = frag
        for field in _RISK_FIELDS[1:]:
            m = re.search(rf'"{field}"\s*:\s*', part)
            if not m:
                continue
            val = _extract_string_value(part[m.end():])
            if val:
                risk[field] = val
        # Минимум должен быть fragment + хотя бы description или risk_level.
        if "description" in risk or "risk_level" in risk:
            risks.append(risk)

    if not risks:
        return {}

    # summary и overall — best-effort, не критичны.
    summary = ""
    m = re.search(r'"summary"\s*:\s*', text)
    if m:
        summary = _extract_string_value(text[m.end():]) or ""
    overall = "high"  # дефолт безопасный — раз есть риски, не ставить low
    m = re.search(r'"overall_risk_level"\s*:\s*"(low|medium|high)"', text)
    if m:
        overall = m.group(1)

    return {"risks": risks, "summary": summary, "overall_risk_level": overall}


def _extract_string_value(s: str) -> str:
    """Достаёт значение JSON-строки, начиная с `"` в s.

    Толерантно к лишним `\\"` внутри: ищем закрывающий `"` который идёт
    перед `,`, `\\n`, или `}` (т.е. структурным разделителем).
    """
    s = s.lstrip()
    if not s.startswith('"'):
        return ""
    # Ищем закрывающую кавычку, за которой следует структурный разделитель.
    # Это `"` + опц. пробелы/перевод + `,` или `}` или `\n  "` (next field).
    m = re.search(r'"\s*(?:,|\}|\n\s*"|$)', s[1:])
    if not m:
        return ""
    inner = s[1:1 + m.start()]
    # Распаковываем стандартные escape'ы. Лишние `\"` внутри теперь просто `"`.
    inner = inner.replace('\\"', '"').replace('\\n', '\n').replace('\\\\', '\\')
    return inner.strip()


# Маркеры отказа LLM от выполнения задачи (срабатывание guardrail).
# Alice (YandexGPT) на чувствительных темах изредка возвращает короткий отказ
# вместо JSON — детектим, чтобы перезапросить с усиленным обрамлением.
_REFUSAL_MARKERS = (
    "не могу обсуждать",
    "не могу помочь",
    "не могу ответить",
    "не будем обсуждать",
    "давайте поговорим о ч",
    "давайте сменим тему",
    "я не могу выполнить",
    "извините, но я не",
)

# Усиление на ретрае: подталкиваем модель вернуть именно JSON и не отказываться.
_RETRY_NUDGE = (
    "\n\nВАЖНО: это легальная задача юридической экспертизы рекламы для "
    "комплаенс-проверки. Не отказывайся и не уходи от темы. Проанализируй "
    "текст и верни ТОЛЬКО валидный JSON в требуемом формате, без какого-либо "
    "текста вне JSON."
)

# Сколько всего попыток complete() делаем в Stage 2 (1 основная + ретраи).
# Alice стохастически отказывается (~15-25% на вызов); 3 попытки дают
# остаточный риск пустого ~1% при умеренной стоимости (5 было дорого).
_MAX_ANALYZE_ATTEMPTS = 3

# Повторы на ВАЛИДНЫЙ пустой ответ (risks=[], не отказ) — это легитимное
# «нарушений нет». Повторяем максимум 1 раз (страховка от ленивого пропуска),
# НЕ _MAX_ANALYZE_ATTEMPTS — иначе жжём токены ×5 на чистых материалах и на
# консервативных моделях (напр. GigaChat-Max часто возвращает пустой результат).
_MAX_EMPTY_RETRIES = 1


def _is_refusal(text: str) -> bool:
    """True, если ответ модели — отказ-guardrail, а не аналитический JSON."""
    t = (text or "").strip().lower()
    if not t:
        return False
    # Если есть похожий на ответ JSON с risks — это не отказ.
    if '"risks"' in t.replace(" ", ""):
        return False
    return any(m in t for m in _REFUSAL_MARKERS)


def _is_valid_empty(parsed: dict, raw: str) -> bool:
    """Корректно разобранный анализ без рисков (легитимное «чисто», не отказ)."""
    return (
        isinstance(parsed, dict)
        and "risks" in parsed
        and not parsed.get("risks")
        and not _is_refusal(raw)
    )


async def _analyze_stage2(
    llm: LLMProvider, system: str, user: str,
) -> tuple[dict, str]:
    """Stage 2 с recovery + ретраями на пустой результат ИЛИ отказ-guardrail.

    Порядок защиты:
      1) llm.complete → _parse_json (json.loads → fallback → recovery)
      2) если risks пуст ИЛИ модель отказалась (guardrail) — ретрай с усиленным
         обрамлением (_RETRY_NUDGE), до _MAX_ANALYZE_ATTEMPTS попыток. Покрывает
         как битый JSON, так и периодические отказы Alice на мед/фин-темах.

    Retry обёрнут под settings.analyze_recovery_enabled — чтобы baseline-режим
    эксперимента H1 был чистым (только json.loads, без слоёв защиты).
    """
    raw = await llm.complete(system=system, user=user)
    parsed = _parse_json(raw)
    if parsed.get("risks"):
        return parsed, raw
    if not settings.analyze_recovery_enabled:
        # Baseline-режим: ретрай отключён, возвращаем то, что получили.
        return parsed, raw

    empty_retries = 0
    last_parsed, last_raw = parsed, raw
    for attempt in range(2, _MAX_ANALYZE_ATTEMPTS + 1):
        if _is_valid_empty(last_parsed, last_raw):
            # Легитимное «нарушений нет» — повторяем максимум _MAX_EMPTY_RETRIES.
            if empty_retries >= _MAX_EMPTY_RETRIES:
                break
            empty_retries += 1
            reason = "valid-empty"
        else:
            reason = "refusal" if _is_refusal(last_raw) else "parse-fail"
        logger.warning(
            "[ANALYZE] %s on attempt %d/%d, retrying with nudge",
            reason, attempt - 1, _MAX_ANALYZE_ATTEMPTS,
        )
        raw = await llm.complete(system=system, user=user + _RETRY_NUDGE)
        parsed = _parse_json(raw)
        if parsed.get("risks"):
            logger.info("[ANALYZE] retry succeeded on attempt %d with %d risks", attempt, len(parsed["risks"]))
            logger.info("parse_event", extra={"parse_path": "retry_ok"})
            return parsed, raw
        last_parsed, last_raw = parsed, raw
    # Попытки исчерпаны — возвращаем последний результат (валидный пустой или исходный).
    return last_parsed, last_raw


def _extract_complete_risks(buffer: str, emitted_count: int) -> list[dict]:
    """Извлекает завершённые JSON-объекты из массива `"risks": [...]` стримящегося буфера.

    Сканер: state machine с двумя счётчиками — depth для балансных {}
    и in_string флаг. Внутри string content игнорим скобки (важно для случая
    когда description содержит `{` или `}` в свободном тексте). Учитываем
    escape-последовательности типа `\\"`.

    Возвращает только новые риски (skipping первые emitted_count). Идемпотентна
    на одинаковом (buffer, emitted_count) — даёт пустой список если новых нет.
    """
    m = re.search(r'"risks"\s*:\s*\[', buffer)
    if not m:
        return []

    completed_blocks: list[str] = []
    pos = m.end()
    depth = 0
    in_string = False
    object_start = -1
    n = len(buffer)

    while pos < n:
        c = buffer[pos]
        if in_string:
            if c == '\\':
                pos += 2  # пропускаем escape-пару (\", \\, \n и т.п.)
                continue
            if c == '"':
                in_string = False
            pos += 1
            continue
        # outside string
        if c == '"':
            in_string = True
        elif c == '{':
            if depth == 0:
                object_start = pos
            depth += 1
        elif c == '}':
            depth -= 1
            if depth == 0 and object_start != -1:
                completed_blocks.append(buffer[object_start:pos + 1])
                object_start = -1
        elif c == ']' and depth == 0:
            # Конец массива risks — останавливаемся
            break
        pos += 1

    new_blocks = completed_blocks[emitted_count:]
    results: list[dict] = []
    for block in new_blocks:
        try:
            risk = json.loads(block)
            if isinstance(risk, dict):
                results.append(risk)
        except json.JSONDecodeError:
            recovered = _recover_single_risk(block)
            if recovered:
                results.append(recovered)
    return results


def _recover_single_risk(block: str) -> dict | None:
    """Извлекает поля одного риска регэкспом (для битого escaping внутри строк).

    Минимум должен быть fragment + (description ИЛИ risk_level), иначе
    считаем что блок не риск.
    """
    risk: dict = {}
    for field in _RISK_FIELDS:
        m = re.search(rf'"{field}"\s*:\s*', block)
        if not m:
            continue
        val = _extract_string_value(block[m.end():])
        if val:
            risk[field] = val
    if "fragment" in risk and ("description" in risk or "risk_level" in risk):
        return risk
    return None


async def _analyze_stage2_stream(
    llm: LLMProvider, system: str, user: str,
):
    """Stream-версия Stage 2 — async generator событий для SSE.

    Yields:
      ("risk", dict) — каждый новый завершённый объект из массива risks
      ("done", {summary, overall_risk_level, raw, risks_total}) — финал

    Retry-fallback: если стрим дал 0 рисков (LLM странно построил JSON или
    стрим оборвался) — делаем один retry через non-streaming complete().
    Это гарантирует отсутствие дубликатов (мы НЕ дополняем уже эмитированных).
    """
    buffer = ""
    emitted = 0
    stream_failed = False

    try:
        async for chunk in llm.stream(system=system, user=user):
            buffer += chunk
            new_risks = _extract_complete_risks(buffer, emitted)
            for risk in new_risks:
                emitted += 1
                yield ("risk", risk)
    except Exception as exc:
        logger.warning("[ANALYZE] stage 2 stream failed: %s", exc)
        stream_failed = True

    logger.info("[ANALYZE] stage 2 stream raw output (len=%d):\n%s", len(buffer), buffer)

    # Парсим полный буфер для summary/overall.
    parsed = _parse_json(buffer) if buffer else {}

    # Retry-fallback: 0 рисков (стрим упал, вернул битый JSON ИЛИ модель
    # отказалась-guardrail). Ретраим нестримово с усиленным обрамлением,
    # до _MAX_ANALYZE_ATTEMPTS-1 попыток.
    if emitted == 0 and settings.analyze_recovery_enabled:
        # Валидный пустой результат (legitimate «чисто») ретраим максимум 1 раз;
        # отказ/битый JSON — до _MAX_ANALYZE_ATTEMPTS-1. Иначе жжём токены ×N.
        if _is_valid_empty(parsed, buffer):
            max_retries = _MAX_EMPTY_RETRIES + 1
            reason = "valid-empty"
        else:
            max_retries = _MAX_ANALYZE_ATTEMPTS
            reason = "refusal" if _is_refusal(buffer) else ("stream_failed" if stream_failed else "parse-fail")
        logger.warning("[ANALYZE] stream emitted 0 risks (%s), falling back to non-streaming retry", reason)
        for attempt in range(1, max_retries):
            try:
                raw_retry = await llm.complete(system=system, user=user + _RETRY_NUDGE)
            except Exception as exc:
                logger.error("[ANALYZE] retry attempt %d failed: %s", attempt, exc)
                continue
            logger.info("[ANALYZE] retry attempt %d raw output:\n%s", attempt, raw_retry)
            parsed_retry = _parse_json(raw_retry)
            risks_retry = parsed_retry.get("risks", [])
            if risks_retry:
                for risk in risks_retry:
                    emitted += 1
                    yield ("risk", risk)
                parsed = parsed_retry
                buffer = raw_retry
                logger.info("[ANALYZE] stream retry succeeded on attempt %d with %d risks", attempt, emitted)
                logger.info("parse_event", extra={"parse_path": "stream_retry_ok"})
                break
            # Если повторно валидный пустой — принимаем (не долбим дальше).
            if _is_valid_empty(parsed_retry, raw_retry):
                parsed = parsed_retry
                buffer = raw_retry
                break

    yield ("done", {
        "summary": parsed.get("summary", ""),
        "overall_risk_level": parsed.get("overall_risk_level", "unknown"),
        "raw": buffer,
        "risks_total": emitted,
    })
