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
RUN pip install --no-cache-dir -r requirements.txt
# Fail the image build early if the native wheels cannot load (e.g. libgomp).
RUN python -c "import faiss, onnxruntime"
COPY --chown=appuser:appuser app ./app

USER appuser
EXPOSE 18082
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:18082/health', timeout=3).read()" || exit 1
ENTRYPOINT ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "18082"]
