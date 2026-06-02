from __future__ import annotations

import logging
from dataclasses import dataclass
from uuid import UUID

import asyncpg
import numpy as np
from pgvector.asyncpg import register_vector

from app.core.retrieval import SearchResult

logger = logging.getLogger(__name__)


@dataclass
class ChunkData:
    index: int
    content: str
    embedding: np.ndarray
    meta: dict


class VectorRepository:
    """Async repository backed by PostgreSQL + pgvector."""

    def __init__(self, pool: asyncpg.Pool) -> None:
        self._pool = pool

    # ------------------------------------------------------------------
    # Documents
    # ------------------------------------------------------------------

    async def add_document(
        self,
        source_id: str,
        title: str,
        doc_type: str,
        year: int | None = None,
        meta: dict | None = None,
    ) -> UUID:
        """Upsert a document and return its UUID."""
        async with self._pool.acquire() as conn:
            row = await conn.fetchrow(
                """
                INSERT INTO rag_documents (source_id, title, doc_type, year, meta, updated_at)
                VALUES ($1, $2, $3, $4, $5::jsonb, NOW())
                ON CONFLICT (source_id) DO UPDATE
                    SET title      = EXCLUDED.title,
                        doc_type   = EXCLUDED.doc_type,
                        year       = EXCLUDED.year,
                        meta       = EXCLUDED.meta,
                        updated_at = NOW()
                RETURNING id
                """,
                source_id,
                title,
                doc_type,
                year,
                _json(meta),
            )
        return row["id"]

    async def list_documents(self) -> list[dict]:
        async with self._pool.acquire() as conn:
            rows = await conn.fetch(
                """
                SELECT
                    d.id::text   AS id,
                    d.source_id,
                    d.title,
                    d.doc_type,
                    d.year,
                    d.updated_at,
                    COUNT(c.id)  AS chunk_count
                FROM rag_documents d
                LEFT JOIN rag_chunks c ON c.document_id = d.id
                GROUP BY d.id, d.source_id, d.title, d.doc_type, d.year, d.updated_at
                ORDER BY d.updated_at DESC
                """
            )
        return [dict(r) for r in rows]

    async def delete_document(self, source_id: str) -> bool:
        async with self._pool.acquire() as conn:
            result = await conn.execute(
                "DELETE FROM rag_documents WHERE source_id = $1", source_id
            )
        return result != "DELETE 0"

    # ------------------------------------------------------------------
    # Chunks
    # ------------------------------------------------------------------

    async def add_chunks(self, document_id: UUID, chunks: list[ChunkData]) -> int:
        """Replace all chunks for a document and insert new ones."""
        async with self._pool.acquire() as conn:
            async with conn.transaction():
                await conn.execute(
                    "DELETE FROM rag_chunks WHERE document_id = $1", document_id
                )
                await conn.executemany(
                    """
                    INSERT INTO rag_chunks (document_id, chunk_index, content, embedding, meta)
                    VALUES ($1, $2, $3, $4, $5::jsonb)
                    """,
                    [
                        (
                            document_id,
                            c.index,
                            c.content,
                            c.embedding,
                            _json(c.meta),
                        )
                        for c in chunks
                    ],
                )
        return len(chunks)

    # ------------------------------------------------------------------
    # Search
    # ------------------------------------------------------------------

    async def dense_search(
        self, embedding: np.ndarray, top_k: int = 16,
        document_ids: list[str] | None = None,
    ) -> list[SearchResult]:
        # score = косинусная близость в [0..1] (vector_cosine_ops) — годится для
        # абсолютного порога релевантности в scoped-поиске.
        doc_filter = ""
        params: list = [embedding, top_k]
        if document_ids:
            doc_filter = " AND rc.document_id = ANY($3::uuid[])"
            params.append(list(document_ids))
        async with self._pool.acquire() as conn:
            rows = await conn.fetch(
                f"""
                SELECT
                    rc.id::text            AS chunk_id,
                    rc.document_id::text   AS document_id,
                    rc.content,
                    rc.meta,
                    1 - (rc.embedding <=> $1::vector) AS score
                FROM rag_chunks rc
                WHERE rc.embedding IS NOT NULL{doc_filter}
                ORDER BY rc.embedding <=> $1::vector
                LIMIT $2
                """,
                *params,
            )
        return [_row_to_result(r) for r in rows]

    async def fts_search(
        self, query: str, top_k: int = 16,
        document_ids: list[str] | None = None,
    ) -> list[SearchResult]:
        doc_filter = ""
        params: list = [query, top_k]
        if document_ids:
            doc_filter = " AND rc.document_id = ANY($3::uuid[])"
            params.append(list(document_ids))
        async with self._pool.acquire() as conn:
            rows = await conn.fetch(
                f"""
                SELECT
                    rc.id::text            AS chunk_id,
                    rc.document_id::text   AS document_id,
                    rc.content,
                    rc.meta,
                    ts_rank(
                        to_tsvector('russian', rc.content),
                        plainto_tsquery('russian', $1)
                    ) AS score
                FROM rag_chunks rc
                WHERE to_tsvector('russian', rc.content) @@ plainto_tsquery('russian', $1){doc_filter}
                ORDER BY score DESC
                LIMIT $2
                """,
                *params,
            )
        return [_row_to_result(r) for r in rows]

    async def fetch_by_articles(
        self,
        article_refs: list[dict],
        document_ids: list[str] | None = None,
    ) -> list[SearchResult]:
        """Direct lookup: fetch chunks by (law number, article number) pairs.

        article_refs format: [{"law": "156", "article": "51"}, ...]
        Uses LIKE '%<number>%' to match stored law names like "ФЗ 156 ФЗ 29 11 2001".
        Returns chunks ordered by law, article, chunk_index (preserves article text order).
        Score is set to 1.0 so these chunks always rank above retrieval results.

        document_ids — опциональный whitelist UUID документов. Если задан, статьи
        берутся ТОЛЬКО из этих документов (выбор НПА пользователем). Пустой/None —
        поиск по всей базе (текущее поведение по умолчанию, без регрессий).
        """
        if not article_refs:
            return []

        # meta.article в БД хранится с trailing dot (например "5.", "38."),
        # а классификатор возвращает номер без точки. Сравниваем нормализованные
        # значения через rtrim точки с обеих сторон.
        conditions = []
        params: list = []
        for i, ref in enumerate(article_refs):
            law_param = i * 2 + 1
            art_param = i * 2 + 2
            conditions.append(
                f"(rc.meta->>'law' LIKE '%' || ${law_param} || '%' "
                f"AND rtrim(rc.meta->>'article', '.') = rtrim(${art_param}, '.'))"
            )
            params.extend([str(ref["law"]), str(ref["article"])])

        where_clause = " OR ".join(conditions)

        # Опциональный скоуп по выбранным документам.
        doc_filter = ""
        if document_ids:
            doc_param = len(params) + 1
            doc_filter = f" AND rc.document_id = ANY(${doc_param}::uuid[])"
            params.append(list(document_ids))

        query = f"""
            SELECT
                rc.id::text          AS chunk_id,
                rc.document_id::text AS document_id,
                rc.content,
                rc.meta,
                1.0                  AS score
            FROM rag_chunks rc
            WHERE ({where_clause}){doc_filter}
            ORDER BY rc.meta->>'law', rc.meta->>'article', rc.chunk_index
        """

        async with self._pool.acquire() as conn:
            rows = await conn.fetch(query, *params)
        return [_row_to_result(r) for r in rows]

    async def fetch_document_chunks(self, document_ids: list[str]) -> list[SearchResult]:
        """Все чанки указанных документов в исходном порядке (для whole-doc контекста).

        Score=1.0 — выбранные пользователем доки авторитетны. Порядок по
        (document_id, chunk_index) восстанавливает текст документа целиком.
        """
        if not document_ids:
            return []
        async with self._pool.acquire() as conn:
            rows = await conn.fetch(
                """
                SELECT
                    rc.id::text          AS chunk_id,
                    rc.document_id::text AS document_id,
                    rc.content,
                    rc.meta,
                    1.0                  AS score
                FROM rag_chunks rc
                WHERE rc.document_id = ANY($1::uuid[])
                ORDER BY rc.document_id, rc.chunk_index
                """,
                list(document_ids),
            )
        return [_row_to_result(r) for r in rows]

    async def get_documents_structure(self, document_ids: list[str]) -> dict[str, dict]:
        """На каждый документ: {total_chars, has_articles} — для выбора стратегии
        (whole-doc vs scoped-retrieval) и бюджета контекста.

        has_articles = есть хотя бы один чанк с числовым meta.article (т.е. документ
        статейный: ФЗ/кодекс). Не-статейные (Указания ЦБ и т.п.) → has_articles=False.
        """
        if not document_ids:
            return {}
        async with self._pool.acquire() as conn:
            rows = await conn.fetch(
                """
                SELECT
                    rc.document_id::text                        AS id,
                    d.title                                     AS title,
                    COALESCE(SUM(char_length(rc.content)), 0)   AS total_chars,
                    bool_or(rc.meta->>'article' ~ '^[0-9]')     AS has_articles
                FROM rag_chunks rc
                JOIN rag_documents d ON d.id = rc.document_id
                WHERE rc.document_id = ANY($1::uuid[])
                GROUP BY rc.document_id, d.title
                """,
                list(document_ids),
            )
        return {
            r["id"]: {
                "title": r["title"],
                "total_chars": int(r["total_chars"]),
                "has_articles": bool(r["has_articles"]),
            }
            for r in rows
        }

    # ------------------------------------------------------------------
    # Stats
    # ------------------------------------------------------------------

    async def get_stats(self) -> dict:
        async with self._pool.acquire() as conn:
            row = await conn.fetchrow(
                """
                SELECT
                    (SELECT COUNT(*) FROM rag_documents) AS documents,
                    (SELECT COUNT(*) FROM rag_chunks)    AS chunks
                """
            )
        return {"documents": row["documents"], "chunks": row["chunks"]}


# ------------------------------------------------------------------
# Helpers
# ------------------------------------------------------------------

def _json(d: dict | None) -> str:
    import json

    return json.dumps(d or {})


def _row_to_result(row: asyncpg.Record) -> SearchResult:
    import json

    meta = row["meta"]
    if isinstance(meta, str):
        meta = json.loads(meta)
    return SearchResult(
        chunk_id=row["chunk_id"],
        document_id=row["document_id"],
        content=row["content"],
        score=float(row["score"]),
        meta=meta or {},
    )


async def create_pool(database_url: str) -> asyncpg.Pool:
    """Create asyncpg pool with pgvector codec registered."""
    conn = await asyncpg.connect(database_url)
    try:
        await conn.execute("CREATE EXTENSION IF NOT EXISTS vector")
    finally:
        await conn.close()

    pool = await asyncpg.create_pool(
        database_url,
        init=register_vector,
        min_size=2,
        max_size=10,
    )
    logger.info("Database pool created")
    return pool
