"""PHASE16-FINAL 相关性门控校准：同一批查询同时记录原始双通道分数与 Go 门控结果。

运行方式（一次性只读容器，令牌由 *_FILE 在进程内读取，不出现在命令行/输出）：
    docker run --rm --network ai-health_default \
      -v <repo>/rag:/host-rag:ro -v <secrets>:/run/secrets:ro \
      -e RAG_INTERNAL_TOKEN_FILE=/run/secrets/rag_internal_token \
      -e RAG_GO_INTERNAL_TOKEN_FILE=/run/secrets/rag_go_internal_token \
      -e RAG_GO_BASE_URL=http://api:8080 \
      ai-health-rag:r6g-20261128 \
      python /host-rag/eval/run_relevance_calibration.py \
        --eval-set /host-rag/eval/relevance_calibration_set.json \
        --sidecar-url http://rag:18082

输出：每条查询的原始 FAISS/BM25/RRF 名次与分数、经 Evidence Relevance Gate 后的返回结果、
门控丢弃数，以及 hit / false_kill / false_admit / wrong_doc / correct_no_evidence 判定。
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
from typing import Any

import httpx

from app.config import Settings

GO_SEARCH_PATH = "/internal/v1/knowledge/retrieval/search"
SIDECAR_HYBRID_PATH = "/internal/v1/retrieval/hybrid"
RAW_TOP_K = 30


def go_search(
    client: httpx.Client, token: str, query: str, top_k: int
) -> dict[str, Any]:
    response = client.post(
        GO_SEARCH_PATH,
        json={"query": query, "topK": top_k},
        headers={"X-Internal-Token": token},
    )
    response.raise_for_status()
    body = response.json()
    if body.get("code") != 0:
        raise RuntimeError(
            f"Go 检索失败 code={body.get('code')} message={body.get('message')}"
        )
    return body.get("data") or {}


def raw_search(
    client: httpx.Client, token: str, query: str, top_k: int = RAW_TOP_K
) -> dict[str, Any]:
    response = client.post(
        SIDECAR_HYBRID_PATH,
        json={"query": query, "topK": top_k},
        headers={"X-Internal-Token": token},
    )
    response.raise_for_status()
    return response.json()


def hit_summary(hit: dict[str, Any]) -> dict[str, Any]:
    return {
        "chunkId": hit.get("chunkId"),
        "documentId": hit.get("documentId"),
        "documentKey": hit.get("documentKey"),
        "chunkIndex": hit.get("chunkIndex"),
        "faissRank": hit.get("faissRank"),
        "faissScore": hit.get("faissScore"),
        "bm25Rank": hit.get("bm25Rank"),
        "bm25Score": hit.get("bm25Score"),
        "rrfScore": hit.get("rrfScore"),
        "preview": str(hit.get("content") or "")[:30],
    }


def classify(expected: set[str], returned: list[str]) -> str:
    returned_set = {key for key in returned if key}
    if expected:
        if expected & returned_set:
            return "hit"
        if returned_set:
            return "wrong_doc"
        return "false_kill"
    return "false_admit" if returned_set else "correct_no_evidence"


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--eval-set", required=True)
    parser.add_argument("--sidecar-url", default="http://rag:18082")
    parser.add_argument("--out", default="")
    parser.add_argument("--top-k", type=int, default=5)
    args = parser.parse_args()

    settings = Settings.from_env()
    go_token = settings.effective_go_token
    rag_token = settings.internal_token
    if not go_token or not rag_token:
        raise SystemExit("缺少内部令牌：RAG_GO_INTERNAL_TOKEN / RAG_INTERNAL_TOKEN")

    payload = json.loads(Path(args.eval_set).read_text(encoding="utf-8"))
    queries = payload["queries"]

    rows: list[dict[str, Any]] = []
    with httpx.Client(
        base_url=settings.go_base_url, timeout=60.0
    ) as go_client, httpx.Client(base_url=args.sidecar_url.rstrip("/"), timeout=60.0) as raw_client:
        for item in queries:
            raw = raw_search(raw_client, rag_token, item["query"])
            gated = go_search(go_client, go_token, item["query"], args.top_k)
            returned = [
                str(entry.get("documentKey") or "")
                for entry in gated.get("items") or []
            ]
            expected = {str(key) for key in item.get("expectedDocKeys") or []}
            outcome = classify(expected, returned)
            rows.append(
                {
                    "id": item["id"],
                    "category": item["category"],
                    "query": item["query"],
                    "expectedDocKeys": sorted(expected),
                    "returnedDocKeys": returned,
                    "returned": gated.get("returned"),
                    "gatedOut": gated.get("gatedOut") or 0,
                    "indexVersionId": gated.get("indexVersionId"),
                    "mode": gated.get("mode"),
                    "outcome": outcome,
                    "rawTop3": [hit_summary(hit) for hit in (raw.get("hits") or [])[:3]],
                    "gatedItems": [
                        hit_summary(entry) for entry in gated.get("items") or []
                    ],
                }
            )

    print("| 编号 | 类别 | 查询 | 期望 docKey | 返回 docKey | 门控丢弃 | Top1 FAISS | Top1 BM25 | 判定 |")
    print("| --- | --- | --- | --- | --- | ---: | ---: | ---: | --- |")
    for row in rows:
        top = (row["rawTop3"] or [{}])[0]
        print(
            f"| {row['id']} | {row['category']} | {row['query']} | "
            f"{','.join(row['expectedDocKeys']) or '-'} | "
            f"{','.join(row['returnedDocKeys']) or '-'} | "
            f"{row['gatedOut']} | {top.get('faissScore')} | {top.get('bm25Score')} | "
            f"{row['outcome']} |"
        )

    counts: dict[str, dict[str, int]] = {}
    for row in rows:
        bucket = counts.setdefault(row["category"], {})
        bucket[row["outcome"]] = bucket.get(row["outcome"], 0) + 1
    print()
    print(json.dumps({"outcomeByCategory": counts}, ensure_ascii=False, indent=2))

    false_kills = [row["id"] + ":" + row["query"] for row in rows if row["outcome"] == "false_kill"]
    false_admits = [row["id"] + ":" + row["query"] for row in rows if row["outcome"] == "false_admit"]
    print("false_kill:", json.dumps(false_kills, ensure_ascii=False))
    print("false_admit:", json.dumps(false_admits, ensure_ascii=False))

    if args.out:
        out = Path(args.out)
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(
            json.dumps(
                {
                    "evalSet": args.eval_set,
                    "topK": args.top_k,
                    "rawTopK": RAW_TOP_K,
                    "summary": {"outcomeByCategory": counts},
                    "rows": rows,
                },
                ensure_ascii=False,
                indent=2,
            ),
            encoding="utf-8",
        )
        print(f"结果已写入 {out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
