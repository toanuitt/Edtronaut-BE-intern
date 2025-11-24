-- ============================
-- CREATE TABLE: submissions
-- ============================

CREATE TABLE IF NOT EXISTS submissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    learner_id UUID NOT NULL,
    simulation_id UUID NOT NULL,
    status VARCHAR(20) NOT NULL CHECK (status IN ('IN_PROGRESS', 'SUBMITTED', 'SCORED')),
    submission_data JSONB,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    submitted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_learner_simulation ON submissions (learner_id, simulation_id);
CREATE INDEX IF NOT EXISTS idx_status ON submissions (status);
CREATE INDEX IF NOT EXISTS idx_submitted_at ON submissions (submitted_at);



-- ============================
-- CREATE TABLE: score_jobs
-- ============================

CREATE TABLE IF NOT EXISTS score_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    submission_id UUID NOT NULL REFERENCES submissions(id) ON DELETE CASCADE,
    status VARCHAR(20) NOT NULL CHECK (status IN ('QUEUED', 'RUNNING', 'DONE', 'ERROR')),
    priority INTEGER DEFAULT 0,
    retry_count INTEGER DEFAULT 0,
    max_retries INTEGER DEFAULT 3,
    error_message TEXT,

    -- scoring results
    score DECIMAL(5,2),
    feedback JSONB,
    rubric_scores JSONB,

    -- timestamps
    queued_at TIMESTAMPTZ DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    next_retry_at TIMESTAMPTZ,

    -- idempotency
    idempotency_key VARCHAR(255) UNIQUE
);

CREATE INDEX IF NOT EXISTS idx_score_jobs_status ON score_jobs (status);
CREATE INDEX IF NOT EXISTS idx_score_jobs_submission ON score_jobs (submission_id);
CREATE INDEX IF NOT EXISTS idx_score_jobs_next_retry ON score_jobs (next_retry_at) WHERE status = 'ERROR';
CREATE INDEX IF NOT EXISTS idx_score_jobs_queued_at ON score_jobs (queued_at) WHERE status = 'QUEUED';



-- ============================
-- CREATE TABLE: simulations
-- ============================

CREATE TABLE IF NOT EXISTS simulations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    description TEXT,
    rubric JSONB NOT NULL,
    success_criteria JSONB,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);
