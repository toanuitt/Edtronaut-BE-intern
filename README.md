# Edtronaut BE Intern — Async Scoring Engine

This repository contains an Async Scoring Engine (Assessment Engine) that accepts learner submissions, enqueues scoring jobs, and processes them asynchronously using Redis and a background worker.

**Quick overview**
- **API:** REST endpoints under `/v1` for submissions and score jobs
- **Queue:** Redis list `score_jobs_queue`
- **DB:** PostgreSQL for persistent submissions and job state
- **Docs:** Swagger UI available at `/v1/swagger/*any` and an OpenAPI 3.0 spec at `cmd/docs/openapi.yaml`

**Prerequisites**
- **Go:** 1.20+ (to build and run)
- **Postgres** 
- **Redis** 

**Configuration**
Configuration in `cmd/config/config.yaml`.

**Database migrations**
Apply the provided migration to create `submissions`, `score_jobs`, and `simulations` tables. The SQL file is available at `cmd/migrate/migrations/000001_create-tables.up.sql`.

**How to run**

- **Step 1: Initialize Go Modules**
```
 go mod tidy
```
- **Step 2: Generate API Documentation**
```
make docs
```
- - **Step 3: Start docker**
```
docker compose up
```
- **Step 4: Start the Engine**
```
make run
```


