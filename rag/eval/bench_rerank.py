"""Rerank 性能基准：不同候选数量下的冷启动 / 稳态耗时。

用法（需先启动 Go API 与 Sidecar，模型已下载）：
    python eval/bench_rerank.py --base-url http://127.0.0.1:18082 \
        --token <internal-token> --out ../.tmp/step3c_bench.json

说明：
- 先用 hybrid 取候选，再按候选数量 5/10/20/30 调 rerank；
- 冷启动（模型首次加载 + 首次推理）单独记录，不计入稳态；
- 每个候选数量先 warm-up 一次再采 5 次，报告 mean/median/P95。
"""

from __future__ import annotations

import argparse
import json
import math
import statistics
import time
from pathlib import Path
from typing import Any

import httpx

QUERIES = [
    "高血压患者日常运动需要注意什么",
    "空腹血糖多少算正常",
    "血脂检查前要空腹多久",
]
CANDIDATE_COUNTS = (5, 10, 20, 30)
REPEATS = 5


def percentile(values: list[float], ratio: float) -> float:
    ordered = sorted(values)
    index = min(len(ordered) - 1, max(0, math.ceil(len(ordered) * ratio) - 1))
    return ordered[index]


def to_candidates(hits: list[dict[str, Any]]) -> list[dict[str, Any]]:
    return [
        {
            "chunkId": hit["chunkId"],
            "documentId": hit.get("documentId"),
            "documentVersion": hit.get("documentVersion"),
            "contentHash": hit.get("contentHash"),
            "content": hit["content"],
            "rrfRank": position,
            "rrfScore": hit.get("rrfScore") or 0.0,
            "faissRank": hit.get("faissRank"),
            "faissScore": hit.get("faissScore"),
            "bm25Rank": hit.get("bm25Rank"),
            "bm25Score": hit.get("bm25Score"),
        }
        for position, hit in enumerate(hits, start=1)
    ]


def call_rerank(
    client: httpx.Client, query: str, candidates: list[dict[str, Any]], top_k: int
) -> tuple[float, dict[str, Any]]:
    started = time.perf_counter()
    response = client.post(
        "/internal/v1/retrieval/rerank",
        json={"query": query, "candidates": candidates, "topK": top_k},
    )
    elapsed_ms = (time.perf_counter() - started) * 1000.0
    response.raise_for_status()
    return elapsed_ms, response.json()


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--base-url", default="http://127.0.0.1:18082")
    parser.add_argument("--token", required=True)
    parser.add_argument("--top-k", type=int, default=5)
    parser.add_argument("--out", default="")
    args = parser.parse_args()

    result: dict[str, Any] = {
        "baseUrl": args.base_url,
        "queries": QUERIES,
        "topK": args.top_k,
        "repeats": REPEATS,
        "candidateCounts": list(CANDIDATE_COUNTS),
        "measurements": {},
    }

    with httpx.Client(
        base_url=args.base_url,
        headers={"X-Internal-Token": args.token},
        timeout=120.0,
    ) as client:
        # 先让 hybrid 通路热起来，保证冷启动耗时只包含 rerank 模型加载
        candidates_by_query: dict[str, list[dict[str, Any]]] = {}
        for query in QUERIES:
            response = client.post(
                "/internal/v1/retrieval/hybrid", json={"query": query, "topK": 30}
            )
            response.raise_for_status()
            candidates_by_query[query] = to_candidates(response.json().get("hits") or [])

        first_candidates = candidates_by_query[QUERIES[0]][:CANDIDATE_COUNTS[0]]
        cold_ms, cold_body = call_rerank(client, QUERIES[0], first_candidates, args.top_k)
        result["coldStartMs"] = round(cold_ms, 2)
        result["coldStartModel"] = cold_body.get("model")
        result["coldStartItems"] = cold_body.get("returnedCount")

        for count in CANDIDATE_COUNTS:
            latencies: list[float] = []
            per_query: dict[str, list[float]] = {}
            for query in QUERIES:
                candidates = candidates_by_query[query][:count]
                if len(candidates) < count:
                    continue
                # warm-up 一次，避免把首推理的额外开销算进稳态
                call_rerank(client, query, candidates, args.top_k)
                for _ in range(REPEATS):
                    elapsed_ms, _body = call_rerank(client, query, candidates, args.top_k)
                    latencies.append(elapsed_ms)
                    per_query.setdefault(query, []).append(round(elapsed_ms, 2))
            result["measurements"][str(count)] = {
                "samples": len(latencies),
                "meanMs": round(statistics.fmean(latencies), 2),
                "medianMs": round(statistics.median(latencies), 2),
                "p95Ms": round(percentile(latencies, 0.95), 2),
                "minMs": round(min(latencies), 2),
                "maxMs": round(max(latencies), 2),
                "perQuery": per_query,
            }
            print(
                f"candidates={count:>2} samples={len(latencies):>2} "
                f"mean={result['measurements'][str(count)]['meanMs']}ms "
                f"median={result['measurements'][str(count)]['medianMs']}ms "
                f"p95={result['measurements'][str(count)]['p95Ms']}ms",
                flush=True,
            )

    if args.out:
        out_path = Path(args.out)
        out_path.parent.mkdir(parents=True, exist_ok=True)
        out_path.write_text(json.dumps(result, ensure_ascii=False, indent=2), encoding="utf-8")
        print(f"结果已写入 {out_path}")
    print(f"coldStartMs={result['coldStartMs']}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
