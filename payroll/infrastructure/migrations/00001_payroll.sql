-- +goose Up
-- Columns follow the aggregates' fields; ddd.Root brings id, version and
-- the create, update and delete times.
CREATE TABLE employees (
    id           text PRIMARY KEY,
    version      bigint NOT NULL,
    create_time  timestamptz NOT NULL,
    update_time  timestamptz NOT NULL,
    delete_time  timestamptz,
    name         text NOT NULL,
    email        text NOT NULL UNIQUE,
    salary_minor bigint NOT NULL,
    currency     text NOT NULL,
    bank_account text NOT NULL
);

CREATE TABLE pay_runs (
    id          text PRIMARY KEY,
    version     bigint NOT NULL,
    create_time timestamptz NOT NULL,
    update_time timestamptz NOT NULL,
    delete_time timestamptz,
    period      text NOT NULL UNIQUE,
    status      text NOT NULL,
    currency    text NOT NULL,
    total_minor bigint NOT NULL,
    payslips    jsonb NOT NULL,
    approved_by text NOT NULL DEFAULT '',
    approved_at timestamptz,
    paid_at     timestamptz
);
CREATE INDEX pay_runs_status ON pay_runs (status, create_time);

-- The transactional outbox (porm.OutboxSQL).
CREATE TABLE porm_outbox (
    seq          bigserial PRIMARY KEY,
    id           text COLLATE "C" NOT NULL UNIQUE,
    name         text NOT NULL,
    key          text NOT NULL DEFAULT '',
    occurred_at  timestamptz NOT NULL,
    headers      jsonb NOT NULL DEFAULT '{}',
    data         bytea NOT NULL,
    attempts     integer NOT NULL DEFAULT 0,
    last_error   text,
    published_at timestamptz,
    failed_at    timestamptz
);
CREATE INDEX porm_outbox_pending ON porm_outbox (seq)
    WHERE published_at IS NULL AND failed_at IS NULL;
CREATE INDEX porm_outbox_published ON porm_outbox (published_at)
    WHERE published_at IS NOT NULL;

-- +goose Down
DROP TABLE porm_outbox;
DROP TABLE pay_runs;
DROP TABLE employees;
