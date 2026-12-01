"""检索评测：同一批查询在向量 / BM25 / RRF 混合 / 混合+Rerank 四种模式下对比。

用法（需先启动 Go API 与 Sidecar）：
    python eval/run_retrieval_eval.py --base-url http://127.0.0.1:18082 \
        --token <internal-token> --out ../.tmp/step3c_eval_results.json \
        --modes vector,bm25,hybrid,rerank

评测集 eval/retrieval_eval_set.json 中的期望文档在评测前固定；本脚本只做统计，
不会回写或调整标准答案。

指标定义（每个问题只有一个期望文档，因此 Recall@K 与 Top-K 命中率等价）：
- Top-K 命中率：前 K 条结果中出现期望文档的查询占比；
- MRR：期望文档首次出现的名次的倒数（未命中记 0）；
- Recall@K：前 K 条结果覆盖的期望文档数 / 期望文档数；
- nDCG@K：二元相关性（命中期望文档 gain=1），DCG=Σ gain/log2(position+1)；
- Candidate Recall@N：RRF 候选集合（Top-N）是否包含期望文档，Rerank 不扩大候选，
  因此该指标用于区分「候选召回不足」与「排序不够好」；
- 耗时：单次 HTTP 往返，区分首查（含模型/索引加载）与稳态；rerank 模式额外
  拆分 hybrid 与 rerank 两段耗时。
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

MODES = {
    "vector": "/internal/v1/retrieval/vector",
    "bm25": "/internal/v1/retrieval/bm25",
    "hybrid": "/internal/v1/retrieval/hybrid",
    "rerank": "/internal/v1/retrieval/rerank",
}
HYBRID_PATH = "/internal/v1/retrieval/hybrid"


def load_eval_set(path: Path) -> dict[str, Any]:
    return json.loads(path.read_text(encoding="utf-8"))


def document_of(hit: dict[str, Any]) -> str:
    """文档身份使用稳定 docKey，禁止回退到数据库自增 id。"""
    key = str(hit.get("documentKey") or "").strip()
    if not key:
        raise ValueError(
            f"检索结果缺少 documentKey（chunkId={hit.get('chunkId')}）；"
            "评测集已按 docKey 对齐，不能回退到 documentId"
        )
    return key


def ndcg_at(docs: list[str], expected: list[str], k: int) -> float:
    """二元相关性 nDCG@k：同一文档的多个切片只算一次增益，避免重复计分。"""
    dcg = 0.0
    seen: set[str] = set()
    for position, doc_id in enumerate(docs[:k], start=1):
        if doc_id in expected and doc_id not in seen:
            seen.add(doc_id)
            dcg += 1.0 / math.log2(position + 1)
    ideal = sum(
        1.0 / math.log2(position + 1) for position in range(1, min(len(expected), k) + 1)
    )
    return 0.0 if ideal == 0 else dcg / ideal


def evaluate_query(expected: list[str], hits: list[dict[str, Any]]) -> dict[str, Any]:
    docs = [document_of(hit) for hit in hits]
    rank = 0
    for position, doc_id in enumerate(docs, start=1):
        if doc_id in expected:
            rank = position
            break
    covered = {doc for doc in docs if doc in expected}
    return {
        "rank": rank,
        "rr": 0.0 if rank == 0 else 1.0 / rank,
        "top1": 1 if rank == 1 else 0,
        "top3": 1 if 0 < rank <= 3 else 0,
        "top5": 1 if 0 < rank <= 5 else 0,
        "recall5": len(covered) / len(expected),
        "ndcg5": round(ndcg_at(docs, expected, 5), 6),
    }


def to_candidates(hits: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """把 hybrid 命中转成 rerank 候选：保留原始名次与两路分数。"""
    return [
        {
            "chunkId": hit["chunkId"],
            "documentId": hit.get("documentId"),
            "documentKey": hit.get("documentKey"),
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


def percentile(values: list[float], ratio: float) -> float:
    if not values:
        return 0.0
    ordered = sorted(values)
    index = min(len(ordered) - 1, max(0, math.ceil(len(ordered) * ratio) - 1))
    return ordered[index]


def run_mode(
    client: httpx.Client,
    *,
    mode: str,
    path: str,
    queries: list[dict[str, Any]],
    top_k: int,
    candidate_top_k: int = 20,
) -> dict[str, Any]:
    rows: list[dict[str, Any]] = []
    latencies: list[float] = []
    hybrid_latencies: list[float] = []
    rerank_latencies: list[float] = []
    first_latency = 0.0
    cold_start_ms = 0.0

    if mode == "rerank":
        # 单独记录冷启动（模型首次加载 + 首次推理），不混入稳态统计
        warm = client.post(HYBRID_PATH, json={"query": queries[0]["query"], "topK": 1})
        warm.raise_for_status()
        cold_candidates = to_candidates(warm.json().get("hits") or [])
        started = time.perf_counter()
        response = client.post(
            path,
            json={"query": queries[0]["query"], "candidates": cold_candidates, "topK": 1},
        )
        response.raise_for_status()
        cold_start_ms = (time.perf_counter() - started) * 1000.0

    for index, item in enumerate(queries):
        started = time.perf_counter()
        extra: dict[str, Any] = {}
        if mode == "rerank":
            hybrid_ms_start = time.perf_counter()
            hybrid_response = client.post(
                HYBRID_PATH, json={"query": item["query"], "topK": candidate_top_k}
            )
            hybrid_response.raise_for_status()
            hybrid_body = hybrid_response.json()
            hybrid_ms = (time.perf_counter() - hybrid_ms_start) * 1000.0
            candidates = to_candidates(hybrid_body.get("hits") or [])
            rerank_start = time.perf_counter()
            response = client.post(
                path, json={"query": item["query"], "candidates": candidates, "topK": top_k}
            )
            rerank_ms = (time.perf_counter() - rerank_start) * 1000.0
            response.raise_for_status()
            body = response.json()
            hits = body.get("items") or []
            candidate_docs = [document_of(hit) for hit in hybrid_body.get("hits") or []]
            hybrid_latencies.append(hybrid_ms)
            rerank_latencies.append(rerank_ms)
            extra = {
                "candidateCount": body.get("candidateCount"),
                "candidateRecall": 1
                if any(doc in item["expectedDocKeys"] for doc in candidate_docs)
                else 0,
                "hybridMs": round(hybrid_ms, 2),
                "rerankMs": body.get("rerankMs"),
                "rerankWallMs": round(rerank_ms, 2),
                "scoringMode": body.get("scoringMode"),
            }
        else:
            response = client.post(path, json={"query": item["query"], "topK": top_k})
            response.raise_for_status()
            body = response.json()
            hits = body.get("hits") or []
        elapsed_ms = (time.perf_counter() - started) * 1000.0
        if index == 0:
            first_latency = elapsed_ms
        else:
            latencies.append(elapsed_ms)

        metrics = evaluate_query(item["expectedDocKeys"], hits)
        rows.append(
            {
                "id": item["id"],
                "query": item["query"],
                "type": item["type"],
                "origin": item["origin"],
                "expectedDocKeys": item["expectedDocKeys"],
                "returned": body.get("returned") or body.get("returnedCount"),
                "rejectedCount": body.get("rejectedCount"),
                "latencyMs": round(elapsed_ms, 2),
                **extra,
                "topHits": [
                    {
                        "rank": position,
                        "chunkId": hit["chunkId"],
                        "documentId": hit["documentId"],
                        "documentKey": hit.get("documentKey"),
                        "faissRank": hit.get("faissRank"),
                        "faissScore": hit.get("faissScore"),
                        "bm25Rank": hit.get("bm25Rank"),
                        "bm25Score": hit.get("bm25Score"),
                        "rrfRank": hit.get("rrfRank"),
                        "rrfScore": hit.get("rrfScore"),
                        "rerankRank": hit.get("rerankRank"),
                        "rerankScore": hit.get("rerankScore"),
                        "score": hit.get("score"),
                        "preview": hit["content"][:40],
                    }
                    for position, hit in enumerate(hits, start=1)
                ],
                **metrics,
            }
        )

    steady = latencies or [0.0]
    summary = {
        "mode": mode,
        "queries": len(rows),
        "top1": round(sum(row["top1"] for row in rows) / len(rows), 4),
        "top3": round(sum(row["top3"] for row in rows) / len(rows), 4),
        "top5": round(sum(row["top5"] for row in rows) / len(rows), 4),
        "mrr": round(sum(row["rr"] for row in rows) / len(rows), 4),
        "recall5": round(sum(row["recall5"] for row in rows) / len(rows), 4),
        "ndcg5": round(sum(row["ndcg5"] for row in rows) / len(rows), 4),
        "firstQueryMs": round(first_latency, 2),
        "steadyMeanMs": round(statistics.fmean(steady), 2),
        "steadyMedianMs": round(statistics.median(steady), 2),
        "steadyP95Ms": round(percentile(steady, 0.95), 2),
    }
    if mode == "rerank":
        summary.update(
            {
                "coldStartMs": round(cold_start_ms, 2),
                "candidateRecall": round(
                    sum(row["candidateRecall"] for row in rows) / len(rows), 4
                ),
                "hybridMeanMs": round(statistics.fmean(hybrid_latencies), 2),
                "rerankMeanMs": round(statistics.fmean(rerank_latencies), 2),
                "rerankP95Ms": round(percentile(rerank_latencies, 0.95), 2),
            }
        )
    return {"summary": summary, "rows": rows}


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--base-url", default="http://127.0.0.1:18082")
    parser.add_argument("--token", default="", help="内部令牌（优先使用 --token-file，避免出现在进程列表）")
    parser.add_argument(
        "--token-file",
        default="",
        help="从只读文件读取内部令牌（推荐；令牌不会出现在命令行或输出中）",
    )
    parser.add_argument("--eval-set", default=str(Path(__file__).with_name("retrieval_eval_set.json")))
    parser.add_argument("--out", default="")
    parser.add_argument("--top-k", type=int, default=5)
    parser.add_argument("--candidate-top-k", type=int, default=20)
    parser.add_argument("--modes", default="vector,bm25,hybrid,rerank")
    args = parser.parse_args()

    token = args.token
    if args.token_file:
        token = Path(args.token_file).read_text(encoding="utf-8").rstrip("\r\n")
    if not token:
        parser.error("必须提供 --token 或 --token-file")

    eval_set = load_eval_set(Path(args.eval_set))
    queries = eval_set["queries"]
    modes = [mode.strip() for mode in args.modes.split(",") if mode.strip()]

    result: dict[str, Any] = {
        "baseUrl": args.base_url,
        "topK": args.top_k,
        "evalSet": str(args.eval_set),
        "documents": eval_set["documents"],
        "modeResults": {},
    }

    with httpx.Client(
        base_url=args.base_url,
        headers={"X-Internal-Token": token},
        timeout=60.0,
    ) as client:
        # 预热：把模型与索引加载的冷启动成本从稳态耗时中剥离
        client.post(MODES["vector"], json={"query": "预热", "topK": 1})
        for mode in modes:
            print(f"running mode={mode} queries={len(queries)} ...", flush=True)
            result["modeResults"][mode] = run_mode(
                client,
                mode=mode,
                path=MODES[mode],
                queries=queries,
                top_k=args.top_k,
                candidate_top_k=args.candidate_top_k,
            )

    print()
    header = "| 指标 | " + " | ".join(modes) + " |"
    print(header)
    print("| --- | " + " | ".join("---:" for _ in modes) + " |")
    for key, label in (
        ("top1", "Top-1 命中率"),
        ("top3", "Top-3 命中率"),
        ("top5", "Top-5 命中率"),
        ("mrr", "MRR"),
        ("recall5", "Recall@5"),
        ("ndcg5", "nDCG@5"),
        ("steadyMeanMs", "稳态平均耗时(ms)"),
        ("steadyMedianMs", "稳态中位耗时(ms)"),
        ("firstQueryMs", "首查耗时(ms)"),
    ):
        cells = [str(result["modeResults"][mode]["summary"][key]) for mode in modes]
        print(f"| {label} | " + " | ".join(cells) + " |")

    if "rerank" in modes:
        rerank = result["modeResults"]["rerank"]["summary"]
        print()
        print(
            "| rerank 专属 | 值 |\n| --- | ---: |\n"
            f"| Candidate Recall@{args.candidate_top_k} | {rerank['candidateRecall']} |\n"
            f"| 冷启动耗时(ms) | {rerank['coldStartMs']} |\n"
            f"| hybrid 段均值(ms) | {rerank['hybridMeanMs']} |\n"
            f"| rerank 段均值(ms) | {rerank['rerankMeanMs']} |\n"
            f"| rerank 段 P95(ms) | {rerank['rerankP95Ms']} |"
        )

    print()
    print("| 查询 | " + " | ".join(f"{mode} 命中名次" for mode in modes) + " |")
    print("| --- | " + " | ".join("---:" for _ in modes) + " |")
    for index, item in enumerate(queries):
        cells = []
        for mode in modes:
            rank = result["modeResults"][mode]["rows"][index]["rank"]
            cells.append(str(rank) if rank else "未命中")
        print(f"| {item['query']} | " + " | ".join(cells) + " |")

    if args.out:
        out_path = Path(args.out)
        out_path.parent.mkdir(parents=True, exist_ok=True)
        out_path.write_text(json.dumps(result, ensure_ascii=False, indent=2), encoding="utf-8")
        print(f"\n结果已写入 {out_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
