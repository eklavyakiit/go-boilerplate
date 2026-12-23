CREATE TABLE users (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 email text NOT NULL UNIQUE CHECK (email = lower(email)),
 password_hash text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE tasks (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 owner_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
 description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 5000),
 completed boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (owner_id, id)
);
CREATE INDEX tasks_owner_created ON tasks (owner_id, created_at DESC, id DESC);

CREATE TABLE refresh_sessions (
 token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
 family_id text NOT NULL,
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 expires_at timestamptz NOT NULL,
 used_at timestamptz,
 revoked_at timestamptz
);
CREATE INDEX refresh_sessions_family ON refresh_sessions (family_id);
CREATE INDEX refresh_sessions_expiration ON refresh_sessions (expires_at);

CREATE TABLE jobs (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 owner_id bigint NOT NULL,
 task_id bigint NOT NULL,
 run_at timestamptz NOT NULL,
 status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','succeeded','dead')),
 attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
 FOREIGN KEY (owner_id, task_id) REFERENCES tasks(owner_id, id) ON DELETE CASCADE
);
CREATE TABLE job_outbox (
 job_id bigint PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
 available_at timestamptz NOT NULL
);
CREATE INDEX job_outbox_due ON job_outbox (available_at, job_id);

CREATE TABLE idempotency_keys (
 owner_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 operation text NOT NULL,
 key text NOT NULL CHECK (length(key) BETWEEN 1 AND 128),
 fingerprint bytea NOT NULL,
 response jsonb,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (owner_id, operation, key)
);
