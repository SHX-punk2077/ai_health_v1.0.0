"""HTTP 响应模型：只暴露处理结果与计数，不返回服务器路径。"""

from __future__ import annotations

from pydantic import BaseModel, Field


class RerankHealth(BaseModel):
    enabled: bool
    ready: bool
    state: str


class HealthResponse(BaseModel):
    status: str
    service: str
    version: str
    python: str
    # Rerank 是增强通道：加载失败时 ready=False，但 /health 仍返回 200
    rerank: RerankHealth | None = None


class ParsePreview(BaseModel):
    format: str
    parser: str
    pageCount: int | None
    blockCount: int
    charCount: int
    rawTextHash: str
    textPreview: str
    warnings: list[str] = Field(default_factory=list)


class ChunkPreview(BaseModel):
    chunkIndex: int
    length: int
    contentHash: str
    headingPath: str | None
    pageNo: int | None
    contentPreview: str


class ChunkResponse(BaseModel):
    format: str
    parser: str
    cleanContentHash: str
    chunkCount: int
    maxChars: int
    overlapChars: int
    chunks: list[ChunkPreview]


class ImportResult(BaseModel):
    documentId: str | None = None
    version: int | None = None
    createdNewVersion: bool | None = None
    chunkCount: int | None = None


class ProcessResponse(BaseModel):
    documentKey: str
    documentId: str | None
    version: int | None
    createdNewVersion: bool | None
    chunkCount: int | None
    documentContentHash: str
    rawContentHash: str
    cleanContentHash: str
    removedHeaderFooterLines: int
    format: str
    parser: str
    pageCount: int | None
    chunkStrategy: dict[str, object]
    tokenCountMethod: str

class IndexBuildResponse(BaseModel):
    scope: str
    indexVersionId: str
    status: str | None
    indexKind: str
    embeddingModel: str
    dimension: int
    metric: str
    chunkCount: int
    faissPath: str
    bm25Path: str
    checksum: str
    builtAt: str
    embedSeconds: float
    bm25Seconds: float
    buildSeconds: float
    indexBytes: int
    bm25Bytes: int
    totalSeconds: float


class VectorSearchRequest(BaseModel):
    query: str
    topK: int = 10


class VectorHit(BaseModel):
    chunkId: str
    documentId: str
    # 稳定业务键：评测/引用按 docKey 对齐，不依赖数据库自增 id。
    documentKey: str = ""
    documentVersion: int
    chunkIndex: int
    contentHash: str
    # 内积分数（cosine 语义）。只是检索排序依据，不代表医学可信度或诊断概率。
    score: float
    content: str


class VectorSearchResponse(BaseModel):
    scope: str
    indexVersionId: str
    embeddingModel: str
    dimension: int
    metric: str
    query: str
    topK: int
    returned: int
    rejectedCount: int
    hits: list[VectorHit]


class HybridSearchRequest(BaseModel):
    query: str
    topK: int = 5


class HybridHit(BaseModel):
    chunkId: str
    documentId: str
    # 稳定业务键：评测/引用按 docKey 对齐，不依赖数据库自增 id。
    documentKey: str = ""
    documentVersion: int
    chunkIndex: int
    contentHash: str
    # 两路原始名次从 1 开始；未命中的通道为 null，不伪造数值。
    faissRank: int | None = None
    faissScore: float | None = None
    bm25Rank: int | None = None
    bm25Score: float | None = None
    # RRF 融合分数：只是排序依据，不代表医学可信度、诊断概率或回答正确率。
    rrfScore: float
    content: str


class HybridSearchResponse(BaseModel):
    scope: str
    indexVersionId: str
    embeddingModel: str
    dimension: int
    indexKind: str
    fingerprintStatus: str
    query: str
    topK: int
    rrfK: int
    faissTopN: int
    bm25TopN: int
    candidateCount: int
    returned: int
    rejectedCount: int
    hits: list[HybridHit]


class RerankCandidate(BaseModel):
    chunkId: str
    # 以下各项由调用方（Go 层）传入并原样回传；仅供参考，Go 必须按 chunkId 自行校验
    documentId: str | None = None
    documentKey: str | None = None
    documentVersion: int | None = None
    contentHash: str | None = None
    content: str
    rrfRank: int
    rrfScore: float
    faissRank: int | None = None
    faissScore: float | None = None
    bm25Rank: int | None = None
    bm25Score: float | None = None


class RerankRequest(BaseModel):
    query: str
    candidates: list[RerankCandidate] = Field(default_factory=list)
    topK: int = 5


class RerankItem(BaseModel):
    chunkId: str
    documentId: str | None = None
    documentKey: str | None = None
    documentVersion: int | None = None
    contentHash: str | None = None
    content: str
    rrfRank: int
    rrfScore: float
    faissRank: int | None = None
    faissScore: float | None = None
    bm25Rank: int | None = None
    bm25Score: float | None = None
    # Cross-Encoder 原始分数：只用于本次候选内部排序，不是概率、不是医学可信度
    rerankRank: int
    rerankScore: float


class RerankResponse(BaseModel):
    items: list[RerankItem]
    model: str
    candidateCount: int
    returnedCount: int
    rerankMs: float
    truncatedCount: int
    scoringMode: str


class RerankStatusResponse(BaseModel):
    enabled: bool
    model: str
    state: str
    ready: bool
    loadSeconds: float
    device: str
    lastError: str | None = None
    candidateLimit: int
    defaultTopK: int
    maxTopK: int
    maxQueryChars: int
    maxDocumentChars: int
    timeoutSeconds: float


class Bm25Hit(BaseModel):
    chunkId: str
    documentId: str
    # 稳定业务键：评测/引用按 docKey 对齐，不依赖数据库自增 id。
    documentKey: str = ""
    documentVersion: int
    chunkIndex: int
    contentHash: str
    bm25Rank: int
    bm25Score: float
    content: str


class Bm25SearchResponse(BaseModel):
    scope: str
    indexVersionId: str
    embeddingModel: str
    dimension: int
    indexKind: str
    query: str
    topK: int
    returned: int
    rejectedCount: int
    hits: list[Bm25Hit]
