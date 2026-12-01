# RAG sidecar image: application code and Python dependencies only.
# Models and indexes are mounted read-only at runtime (see deploy/docker-compose.yml).
FROM python:3.12-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1

# faiss-cpu / onnxruntime need the GNU OpenMP runtime.
RUN apt-get -o Acquire::ForceIPv4=true -o Acquire::http::Timeout=30 -o Acquire::Retries=3 update \
 && apt-get -o Acquire::ForceIPv4=true -o Acquire::http::Timeout=30 -o Acquire::Retries=3 install -y --no-install-recommends libgomp1 \
 && rm -rf /var/lib/apt/lists/*

RUN groupadd --gid 10001 appuser \
 && useradd --uid 10001 --gid appuser --create-home appuser
WORKDIR /app
COPY requirements.txt ./
# 构建期 pip 源：默认走清华镜像（与 backend/Dockerfile 的 ARG GOPROXY 同一做法）。
# 只影响依赖下载，不进入运行时行为；可用 --build-arg PIP_INDEX_URL=... 覆盖。
ARG PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple
RUN pip install --no-cache-dir --index-url "${PIP_INDEX_URL}" -r requirements.txt
# Fail the image build early if the native wheels cannot load (e.g. libgomp).
RUN python -c "import faiss, onnxruntime"
COPY --chown=appuser:appuser app ./app
# 运行期数据目录：模型只读挂载，索引目录可写（索引构建接口会在其中新建版本目录）。
# 以 bind mount 挂载宿主机目录时，实际权限由宿主机决定，需保证 uid 10001 可写。
RUN mkdir -p /app/data/models /app/data/indexes \
 && chown -R appuser:appuser /app/data

USER appuser
EXPOSE 18082
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:18082/health', timeout=3).read()" || exit 1
ENTRYPOINT ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "18082"]
