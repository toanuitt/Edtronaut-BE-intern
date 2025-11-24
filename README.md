# Edtronaut BE Intern — Async Scoring Engine

This repository implements an Async Scoring Engine (Assessment Engine) that:

- Accepts learner submissions via REST APIs
- Persists submissions and scoring jobs in PostgreSQL
- Enqueues scoring jobs to Redis for asynchronous processing
- Runs background worker(s) to compute rubric-based scores and feedback

---

## Quick overview

- API base: `/v1`
- Submission records: `submissions` table
- Scoring jobs: `score_jobs` table, queued to Redis list `score_jobs_queue`
- Swagger UI: `/v1/swagger/*any` (swaggo generated)
- OpenAPI 3.0 spec: `cmd/docs/openapi.yaml`

## Architecture & Design Decisions

- Queueing: Redis list (`LPUSH` / `BRPOP`) provides a lightweight FIFO queue with blocking pop for workers. Chosen for simplicity and low latency.
- Workers: In-process Go goroutines started when Redis is enabled. Each worker `BRPOP`s for a job id, marks the DB row `RUNNING`, fetches submission data and computes score.
- Idempotency: DB updates guard state transitions (e.g., `UPDATE ... WHERE id = $1 AND status IN ('QUEUED','ERROR')`) to avoid double-processing.
- Retries & Backoff: On transient failures, worker calls `HandleJobFailure` which increments `retry_count`, sets `next_retry_at`, marks `ERROR`, and schedules requeue after exponential backoff (2^retry_count seconds, capped). After `max_retries` the job remains `ERROR`.
- Observability: Structured logs via `zap` for lifecycle events (QUEUED → RUNNING → DONE/ERROR). Timestamps for `queued_at`, `started_at`, `completed_at`, `next_retry_at` are persisted.

## Prerequisites

- Go 1.20+
- PostgreSQL (local or remote)
- Redis (local or remote)
- Make (optional, for convenience targets)

There is a `docker-compose.yml` in the repo (if present) you can use to bring up Postgres + Redis quickly.

## Configuration

Primary configuration file: `cmd/config/config.yaml`

Important keys:

- `app.addr` — HTTP listen address (default `:8080`)
- `database.addr` — Postgres connection string
- `redis.addr`, `redis.password`, `redis.db`, `redis.enabled`

You can edit `cmd/config/config.yaml` or use environment-specific Viper configuration.

## Database migrations

Apply migrations found at `cmd/migrate/migrations/000001_create-tables.up.sql` to create required tables:

- `submissions` — stores submission payloads and statuses
- `score_jobs` — stores job lifecycle, score, feedback, retry metadata
- `simulations` — optional simulation metadata and rubric

## Build & Run

1. Ensure Postgres and Redis are reachable and migrations applied.
2. Tidy modules:

```bash
go mod tidy
```

3. Generate API docs (if you change annotations):

```bash
make docs
```

4. Start the service (example using `go run`):

```bash
make run
```


## API Documentation

OpenAPI 3.0 spec: `cmd/docs/openapi.yaml`

Swagger UI: `GET /v1/swagger/*any` (serves generated swagger docs via swaggo). If you prefer OpenAPI 3.0 UI import `cmd/docs/openapi.yaml` into Swagger Editor or Postman.

### Endpoints

1) Create submission

- POST `/v1/submissions`
- Body: { "learner_id": "uuid", "simulation_id": "uuid" }
- Response 201:

```json
{
	"submission_id": "<uuid>",
	"status": "IN_PROGRESS"
}
```

2) Update progress (autosave)

- PATCH `/v1/submissions/{submission_id}`
- Body: arbitrary JSON (submission data)
- Response 200:

```json
{
	"submission_id": "<uuid>",
	"status": "IN_PROGRESS"
}
```

When updating progress, if `scoreRepo` is configured the code attempts to enqueue a scoring job (best-effort) but does not finalize submission.

3) Finalize submission

- POST `/v1/submissions/{submission_id}/submit`
- Marks submission `SUBMITTED` and triggers job enqueue (best-effort).
- Response 200:

```json
{
	"submission_id": "<uuid>",
	"status": "SUBMITTED"
}
```

4) Create scoring job directly (creates submission, sets data, submits, enqueues)

- POST `/v1/score-jobs`
- Body:

```json
{
	"learner_id": "<uuid>",
	"simulation_id": "<uuid>",
	"submission_data": { ... }
}
```

- Response 200:

```json
{
	"job_id": "<uuid>",
	"status": "QUEUED"
}
```

5) Get scoring job status

- GET `/v1/score-jobs/{id}`
- Response 200: returns job fields; status values: `QUEUED`, `RUNNING`, `DONE`, `ERROR`.
- When `DONE` includes `score` and `feedback`.


## Worker internals & scoring logic

- The worker `BRPOP`s a job id from Redis and marks the job `RUNNING` (DB update guarded by WHERE status IN ('QUEUED','ERROR')).
- Scoring logic is intentionally simple and pluggable. Current mock implementation:
	- Stores `rubric_scores` and `feedback` JSON in `score_jobs`.
- On success: mark `DONE` and update submission status to `SCORED` in a transaction.
- On failure: call `HandleJobFailure` to increment retry_count, set `ERROR`, and schedule a requeue using exponential backoff.

## Observability

- Logs: structured logs via `zap`. Look for messages like `worker started`, `job processed`, `job failed`, `scheduling retry`, `job requeued`.
- DB timestamps: `queued_at`, `started_at`, `completed_at`, `next_retry_at` 

## Task

- [ ] Replace in-process backoff with durable delayed queue
- [ ] Add OpenTelemetry tracing and propagate trace IDs in logs
- [ ] Add unit & integration tests for worker, retry, and idempotency behavior

---




