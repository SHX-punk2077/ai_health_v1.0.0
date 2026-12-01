"""问答评测：对 Go 问答接口（/api/v1/ai/chat）跑固定评测集，统计引用命中与关键词覆盖。

用法（需先启动 Go API 与 Sidecar，并准备一个未触发限流的测试账号令牌）：
    python eval/run_qa_eval.py --base-url http://127.0.0.1:18081 \
        --token <jwt-access-token> --out ../.tmp/step4_qa_eval_results.json

评测集 eval/qa_eval_set.json 的期望文档、期望切片与关键词组在评测前固定，
脚本只做统计，不会根据回答结果回写标准答案。

指标定义：
- citationDocHit：任一条引用落在期望文档内（1/0）；
- citationChunkHit：任一条引用落在期望切片内（1/0，更严格）；
- keywordCoverage：命中关键词组数 / 该题关键词组数（每组命中任一别名即算命中）；
- refusalRate：知识库外问题中「没有产生任何引用」的比例（越低越差）；
- 耗时：单次 HTTP 往返；首查单独统计，其余记为稳态。

注意：mock provider 不调用真实模型，只要上下文里有片段就会引用，因此知识库外
问题在当前配置下 refusalRate 预期为 0；该指标用于评测真实 LLM 时的回归对比。
"""

from __future__ import annotations

import argparse
import json
import statistics
import time
from pathlib import Path
from typing import Any

import httpx

CHAT_PATH = "/api/v1/ai/chat"


def load_set(path: Path) -> dict[str, Any]:
    return json.loads(path.read_text(encoding="utf-8"))


def percentile(values: list[float], ratio: float) -> float:
    if not values:
        return 0.0
    ordered = sorted(values)
    position = min(len(ordered) - 1, max(0, int(round(ratio * (len(ordered) - 1)))))
    return ordered[position]


def keyword_coverage(answer: str, groups: list[list[str]]) -> float:
    if not groups:
        return 1.0
    text = answer.lower()
    matched = 0
    for aliases in groups:
        if any(alias.lower() in text for alias in aliases):
            matched += 1
    return matched / len(groups)


def chat(client: httpx.Client, token: str, question: str) -> tuple[dict[str, Any], float]:
    started = time.perf_counter()
    response = client.post(
        CHAT_PATH,
        json={"message": question},
        headers={"Authorization": f"Bearer {token}"},
    )
    if response.status_code == 429:
        # 问答接口按 uid 限流 20 次/分钟；评测集较小时等待一个窗口重试一次。
        time.sleep(61)
        started = time.perf_counter()
        response = client.post(
            CHAT_PATH,
            json={"message": question},
            headers={"Authorization": f"Bearer {token}"},
        )
    elapsed_ms = (time.perf_counter() - started) * 1000.0
    if response.status_code != 200:
        raise RuntimeError(f"问答接口返回 {response.status_code}: {response.text[:300]}")
    envelope = response.json()
    if envelope.get("code") != 0:
        raise RuntimeError(f"业务错误 code={envelope.get('code')} message={envelope.get('message')}")
    return envelope.get("data") or {}, elapsed_ms


def evaluate(item: dict[str, Any], data: dict[str, Any], elapsed_ms: float) -> dict[str, Any]:
    citations = data.get("citations") or []
    answer = data.get("answer") or ""
    # 引用身份统一用稳定 docKey + 文档内 chunkIndex，不依赖数据库自增 id。
    cited_docs = {str(citation.get("documentKey") or "") for citation in citations}
    cited_docs.discard("")
    cited_chunks = {
        (str(citation.get("documentKey") or ""), int(citation.get("chunkIndex") or 0))
        for citation in citations
        if citation.get("documentKey")
    }
    expected_docs = {str(value) for value in item.get("expectedDocKeys") or []}
    expected_chunks = {
        (str(ref["docKey"]), int(ref["chunkIndex"]))
        for ref in item.get("expectedChunks") or []
    }
    groups = item.get("keywordGroups") or []

    if expected_docs:
        doc_hit = 1 if cited_docs & expected_docs else 0
        chunk_hit = 1 if cited_chunks & expected_chunks else 0
    else:
        doc_hit = 0
        chunk_hit = 0

    retrieval = data.get("retrieval") or {}
    return {
        "id": item["id"],
        "question": item["question"],
        "type": item["type"],
        "outOfScope": not expected_docs,
        "expectedDocKeys": sorted(expected_docs),
        "expectedChunks": sorted([f"{key}#{index}" for key, index in expected_chunks]),
        "citationCount": len(citations),
        "citationDocKeys": sorted(cited_docs),
        "citationChunks": sorted([f"{key}#{index}" for key, index in cited_chunks]),
        "citationDocHit": doc_hit,
        "citationChunkHit": chunk_hit,
        "keywordCoverage": round(keyword_coverage(answer, groups), 4),
        "evidenceStatus": data.get("evidenceStatus"),
        "insufficientEvidence": bool(data.get("insufficientEvidence")),
        "mode": data.get("mode"),
        "refused": 1 if (not expected_docs and not citations) else 0,
        "strategy": retrieval.get("strategy"),
        "indexVersionId": retrieval.get("indexVersionId"),
        "candidateCount": retrieval.get("candidateCount"),
        "returnedCount": retrieval.get("returnedCount"),
        "contextChunks": retrieval.get("contextChunks"),
        "rerankUsed": retrieval.get("rerankUsed"),
        "degraded": retrieval.get("degraded"),
        "model": data.get("model"),
        "durationMs": data.get("durationMs"),
        "latencyMs": round(elapsed_ms, 2),
        "answerPreview": answer[:160],
    }


def summarize(rows: list[dict[str, Any]], first_latency: float) -> dict[str, Any]:
    inside = [row for row in rows if not row["outOfScope"]]
    outside = [row for row in rows if row["outOfScope"]]
    steady = [row["latencyMs"] for row in rows[1:]] or [0.0]

    def mean(values: list[float]) -> float:
        return round(statistics.fmean(values), 4) if values else 0.0

    return {
        "questions": len(rows),
        "inScope": len(inside),
        "outOfScope": len(outside),
        "citationDocHitRate": mean([row["citationDocHit"] for row in inside]),
        "citationChunkHitRate": mean([row["citationChunkHit"] for row in inside]),
        "keywordCoverage": mean([row["keywordCoverage"] for row in inside]),
        "avgCitationCount": mean([row["citationCount"] for row in inside]),
        "outOfScopeRefusalRate": mean([row["refused"] for row in outside]),
        "outOfScopeCitedCount": len([row for row in outside if row["citationCount"] > 0]),
        "evidenceStatus": {
            status: len([row for row in rows if row["evidenceStatus"] == status])
            for status in sorted({row["evidenceStatus"] for row in rows})
        },
        "modes": {
            mode: len([row for row in rows if row["mode"] == mode])
            for mode in sorted({row["mode"] for row in rows})
        },
        "indexVersionIds": sorted({row["indexVersionId"] for row in rows}),
        "firstQueryMs": round(first_latency, 2),
        "steadyMeanMs": round(statistics.fmean(steady), 2),
        "steadyMedianMs": round(statistics.median(steady), 2),
        "steadyP95Ms": round(percentile(steady, 0.95), 2),
        "serviceDurationMeanMs": mean([row["durationMs"] or 0 for row in rows[1:]]),
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="问答评测（引用命中 / 关键词覆盖 / 时延）")
    parser.add_argument("--base-url", default="http://127.0.0.1:18081")
    parser.add_argument("--token", required=True)
    parser.add_argument("--set", default=str(Path(__file__).with_name("qa_eval_set.json")))
    parser.add_argument("--out", default="")
    parser.add_argument("--pause", type=float, default=0.3, help="每题之间的间隔秒数")
    args = parser.parse_args()

    payload = load_set(Path(args.set))
    questions = payload["questions"]
    rows: list[dict[str, Any]] = []
    first_latency = 0.0

    with httpx.Client(base_url=args.base_url.rstrip("/"), timeout=120.0) as client:
        for index, item in enumerate(questions):
            data, elapsed_ms = chat(client, args.token, item["question"])
            if index == 0:
                first_latency = elapsed_ms
            rows.append(evaluate(item, data, elapsed_ms))
            if args.pause:
                time.sleep(args.pause)

    summary = summarize(rows, first_latency)
    result = {"set": payload.get("name"), "baseUrl": args.base_url, "summary": summary, "rows": rows}

    if args.out:
        out_path = Path(args.out)
        out_path.parent.mkdir(parents=True, exist_ok=True)
        out_path.write_text(json.dumps(result, ensure_ascii=False, indent=2), encoding="utf-8")

    print("| 题号 | 类型 | 引用数 | 引用文档 | 文档命中 | 切片命中 | 关键词覆盖 | 证据状态 | 时延(ms) |")
    print("| --- | --- | --- | --- | --- | --- | --- | --- | --- |")
    for row in rows:
        print(
            f"| {row['id']} | {row['type']} | {row['citationCount']} | "
            f"{','.join(row['citationDocKeys']) or '-'} | "
            f"{row['citationDocHit']} | {row['citationChunkHit']} | "
            f"{row['keywordCoverage']:.2f} | {row['evidenceStatus']} | {row['latencyMs']:.2f} |"
        )
    print()
    print(json.dumps(summary, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
