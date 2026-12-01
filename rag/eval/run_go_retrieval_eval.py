"""冻结检索评测集（docKey 身份）在 Go 生产检索路径上的评测。

为什么需要本脚本：
- rag/eval/run_retrieval_eval.py 对 Python Sidecar 的四种检索模式做对比；
- 本脚本调用 Go 内部检索入口 /internal/v1/knowledge/retrieval/search，走完整的
  “混合检索 → Evidence Relevance Gate → 回表校验”生产路径，并按稳定 docKey 计分。

运行方式（一次性只读容器；令牌由 *_FILE 在进程内读取）：
    docker run --rm --network ai-health_default --entrypoint python \
      -v <repo>/rag:/host-rag:ro -v <repo>/rag/eval:/out \
      -v <secrets>:/run/secrets:ro -e PYTHONPATH=/app \
      -e RAG_INTERNAL_TOKEN_FILE=/run/secrets/rag_internal_token \
      -e RAG_GO_INTERNAL_TOKEN_FILE=/run/secrets/rag_go_internal_token \
      -e RAG_GO_BASE_URL=http://api:8080 \
      ai-health-rag:r6g-20261128 /host-rag/eval/run_go_retrieval_eval.py \
        --eval-set /host-rag/eval/retrieval_eval_set.json --out /out/go_retrieval_eval_results.json
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
from typing import Any

import httpx

from app.config import Settings

GO_SEARCH_PATH = "/internal/v1/knowledge/retrieval/search"


def search(client: httpx.Client, token: str, query: str, top_k: int) -> dict[str, Any]:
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


def document_keys(items: list[dict[str, Any]]) -> list[str]:
    keys: list[str] = []
    for item in items:
        key = str(item.get("documentKey") or "").strip()
        if not key:
            raise ValueError(
                f"检索结果缺少 documentKey（chunkId={item.get('chunkId')}）；"
                "冻结评测集已按 docKey 对齐"
            )
        keys.append(key)
    return keys


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--eval-set", required=True)
    parser.add_argument("--out", default="")
    parser.add_argument("--top-k", type=int, default=5)
    args = parser.parse_args()

    settings = Settings.from_env()
    token = settings.effective_go_token
    if not token:
        raise SystemExit("缺少 RAG_GO_INTERNAL_TOKEN / RAG_INTERNAL_TOKEN")

    payload = json.loads(Path(args.eval_set).read_text(encoding="utf-8"))
    rows: list[dict[str, Any]] = []
    with httpx.Client(base_url=settings.go_base_url, timeout=60.0) as client:
        for item in payload["queries"]:
            data = search(client, token, item["query"], args.top_k)
            keys = document_keys(data.get("items") or [])
            expected = [str(key) for key in item.get("expectedDocKeys") or []]
            rank = 0
            for position, key in enumerate(keys, start=1):
                if key in expected:
                    rank = position
                    break
            rows.append(
                {
                    "id": item["id"],
                    "query": item["query"],
                    "type": item["type"],
                    "origin": item.get("origin"),
                    "expectedDocKeys": expected,
                    "returnedDocKeys": keys,
                    "returned": data.get("returned"),
                    "gatedOut": data.get("gatedOut") or 0,
                    "indexVersionId": data.get("indexVersionId"),
                    "mode": data.get("mode"),
                    "degraded": data.get("degraded"),
                    "rank": rank,
                    "rr": 0.0 if rank == 0 else 1.0 / rank,
                    "top1": 1 if rank == 1 else 0,
                    "top3": 1 if 0 < rank <= 3 else 0,
                    "top5": 1 if 0 < rank <= 5 else 0,
                }
            )

    summary = {
        "queries": len(rows),
        "top1": round(sum(row["top1"] for row in rows) / len(rows), 4),
        "top3": round(sum(row["top3"] for row in rows) / len(rows), 4),
        "top5": round(sum(row["top5"] for row in rows) / len(rows), 4),
        "mrr": round(sum(row["rr"] for row in rows) / len(rows), 4),
        "miss": len([row for row in rows if row["rank"] == 0]),
        "indexVersionIds": sorted(
            {str(row["indexVersionId"]) for row in rows if row["indexVersionId"]}
        ),
    }

    print("| 编号 | 查询 | 期望 docKey | 返回 docKey | 名次 | 门控丢弃 |")
    print("| --- | --- | --- | --- | ---: | ---: |")
    for row in rows:
        print(
            f"| {row['id']} | {row['query']} | {','.join(row['expectedDocKeys']) or '-'} | "
            f"{','.join(row['returnedDocKeys']) or '-'} | {row['rank'] or '未命中'} | {row['gatedOut']} |"
        )
    print()
    print(json.dumps(summary, ensure_ascii=False, indent=2))

    if args.out:
        out = Path(args.out)
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(
            json.dumps(
                {"evalSet": args.eval_set, "topK": args.top_k, "summary": summary, "rows": rows},
                ensure_ascii=False,
                indent=2,
            ),
            encoding="utf-8",
        )
        print(f"结果已写入 {out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
