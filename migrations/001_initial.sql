CREATE TABLE users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    email TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('producer','inheritor','designer','store','inspector','settlement')),
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE sessions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TEXT NOT NULL,
    revoked_at TEXT,
    last_seen_at TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX idx_sessions_user_expiry ON sessions(user_id, expires_at);

CREATE TABLE producers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_user_id INTEGER NOT NULL UNIQUE REFERENCES users(id),
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('tea','food','heritage','creative')),
    qualification_ref TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('pending','approved','rejected','suspended')),
    reviewed_by INTEGER REFERENCES users(id),
    reviewed_at TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_producers_state ON producers(state, kind);

CREATE TABLE culture_grants (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    reference TEXT NOT NULL UNIQUE,
    rights_holder_user_id INTEGER NOT NULL REFERENCES users(id),
    grantee_producer_id INTEGER NOT NULL REFERENCES producers(id),
    category TEXT NOT NULL,
    territory TEXT NOT NULL,
    valid_from TEXT NOT NULL,
    valid_until TEXT NOT NULL,
    quota INTEGER NOT NULL CHECK (quota > 0),
    consumed INTEGER NOT NULL DEFAULT 0 CHECK (consumed >= 0),
    state TEXT NOT NULL CHECK (state IN ('draft','active','expired','revoked')),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    CHECK (consumed <= quota),
    CHECK (valid_until > valid_from)
);
CREATE INDEX idx_grants_expiry ON culture_grants(state, valid_until);

CREATE TABLE product_batches (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    trace_code TEXT NOT NULL UNIQUE,
    producer_id INTEGER NOT NULL REFERENCES producers(id),
    grant_id INTEGER REFERENCES culture_grants(id),
    category TEXT NOT NULL CHECK (category IN ('tea','food','heritage','creative')),
    title TEXT NOT NULL,
    produced_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    submitted_quantity INTEGER NOT NULL CHECK (submitted_quantity > 0),
    accepted_quantity INTEGER NOT NULL DEFAULT 0 CHECK (accepted_quantity >= 0),
    available_quantity INTEGER NOT NULL DEFAULT 0 CHECK (available_quantity >= 0),
    isolated_quantity INTEGER NOT NULL DEFAULT 0 CHECK (isolated_quantity >= 0),
    state TEXT NOT NULL CHECK (state IN ('submitted','accepted','rejected','recalled','closed')),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    CHECK (expires_at > produced_at),
    CHECK (accepted_quantity <= submitted_quantity),
    CHECK (available_quantity + isolated_quantity <= accepted_quantity)
);
CREATE INDEX idx_batches_producer_state ON product_batches(producer_id, state);
CREATE INDEX idx_batches_expiry ON product_batches(state, expires_at);

CREATE TABLE batch_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    batch_id INTEGER NOT NULL REFERENCES product_batches(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    from_party TEXT NOT NULL,
    to_party TEXT NOT NULL,
    quantity INTEGER NOT NULL CHECK (quantity >= 0),
    actor_user_id INTEGER NOT NULL REFERENCES users(id),
    request_id TEXT NOT NULL,
    details TEXT NOT NULL DEFAULT '{}',
    occurred_at TEXT NOT NULL
);
CREATE INDEX idx_batch_events_trace ON batch_events(batch_id, occurred_at, id);

CREATE TABLE transfers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    reference TEXT NOT NULL UNIQUE,
    batch_id INTEGER NOT NULL REFERENCES product_batches(id),
    from_party TEXT NOT NULL,
    store_user_id INTEGER NOT NULL REFERENCES users(id),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    state TEXT NOT NULL CHECK (state IN ('prepared','in_transit','received','cancelled')),
    version INTEGER NOT NULL DEFAULT 1,
    dispatched_at TEXT,
    received_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_transfers_store_state ON transfers(store_user_id, state);

CREATE TABLE consignments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    reference TEXT NOT NULL UNIQUE,
    transfer_id INTEGER NOT NULL UNIQUE REFERENCES transfers(id),
    batch_id INTEGER NOT NULL REFERENCES product_batches(id),
    store_user_id INTEGER NOT NULL REFERENCES users(id),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    sold_quantity INTEGER NOT NULL DEFAULT 0 CHECK (sold_quantity >= 0),
    isolated_quantity INTEGER NOT NULL DEFAULT 0 CHECK (isolated_quantity >= 0),
    unit_price_cents INTEGER NOT NULL CHECK (unit_price_cents > 0),
    state TEXT NOT NULL CHECK (state IN ('draft','active','withdrawn','closed')),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    CHECK (sold_quantity + isolated_quantity <= quantity)
);
CREATE INDEX idx_consignments_store_state ON consignments(store_user_id, state);

CREATE TABLE sales (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    reference TEXT NOT NULL UNIQUE,
    consignment_id INTEGER NOT NULL REFERENCES consignments(id),
    batch_id INTEGER NOT NULL REFERENCES product_batches(id),
    store_user_id INTEGER NOT NULL REFERENCES users(id),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    gross_cents INTEGER NOT NULL CHECK (gross_cents > 0),
    occurred_at TEXT NOT NULL,
    settlement_id INTEGER,
    created_at TEXT NOT NULL
);
CREATE INDEX idx_sales_unsettled ON sales(settlement_id, occurred_at, id);

CREATE TABLE quality_disputes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    reference TEXT NOT NULL UNIQUE,
    batch_id INTEGER NOT NULL REFERENCES product_batches(id),
    consignment_id INTEGER REFERENCES consignments(id),
    opened_by INTEGER NOT NULL REFERENCES users(id),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    reason TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('open','released','return_required','recall_required')),
    resolution_note TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    resolved_at TEXT
);
CREATE INDEX idx_disputes_batch_state ON quality_disputes(batch_id, state);

CREATE TABLE recalls (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    reference TEXT NOT NULL UNIQUE,
    batch_id INTEGER NOT NULL REFERENCES product_batches(id),
    dispute_id INTEGER REFERENCES quality_disputes(id),
    initiated_by INTEGER NOT NULL REFERENCES users(id),
    target_quantity INTEGER NOT NULL CHECK (target_quantity > 0),
    recovered_quantity INTEGER NOT NULL DEFAULT 0 CHECK (recovered_quantity >= 0),
    state TEXT NOT NULL CHECK (state IN ('planned','active','completed','cancelled')),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    CHECK (recovered_quantity <= target_quantity)
);
CREATE INDEX idx_recalls_batch_state ON recalls(batch_id, state);

CREATE TABLE returns (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    reference TEXT NOT NULL UNIQUE,
    recall_id INTEGER REFERENCES recalls(id),
    dispute_id INTEGER REFERENCES quality_disputes(id),
    batch_id INTEGER NOT NULL REFERENCES product_batches(id),
    store_user_id INTEGER NOT NULL REFERENCES users(id),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    destination TEXT NOT NULL,
    received_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    CHECK (recall_id IS NOT NULL OR dispute_id IS NOT NULL)
);

CREATE TABLE settlements (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    reference TEXT NOT NULL UNIQUE,
    period_start TEXT NOT NULL,
    period_end TEXT NOT NULL,
    producer_cents INTEGER NOT NULL CHECK (producer_cents >= 0),
    store_cents INTEGER NOT NULL CHECK (store_cents >= 0),
    rights_cents INTEGER NOT NULL CHECK (rights_cents >= 0),
    gross_cents INTEGER NOT NULL CHECK (gross_cents >= 0),
    state TEXT NOT NULL CHECK (state IN ('draft','posted','void')),
    version INTEGER NOT NULL DEFAULT 1,
    posted_by INTEGER REFERENCES users(id),
    posted_at TEXT,
    created_at TEXT NOT NULL,
    CHECK (period_end > period_start),
    CHECK (producer_cents + store_cents + rights_cents = gross_cents)
);
CREATE UNIQUE INDEX idx_settlement_period ON settlements(period_start, period_end);

CREATE TABLE idempotency_records (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    actor_user_id INTEGER NOT NULL REFERENCES users(id),
    operation TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    result_ref TEXT NOT NULL,
    response_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    UNIQUE(actor_user_id, operation, idempotency_key)
);
CREATE INDEX idx_idempotency_expiry ON idempotency_records(expires_at);

CREATE TABLE audit_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    actor_user_id INTEGER REFERENCES users(id),
    request_id TEXT NOT NULL,
    object_type TEXT NOT NULL,
    object_ref TEXT NOT NULL,
    action TEXT NOT NULL,
    outcome TEXT NOT NULL,
    details TEXT NOT NULL DEFAULT '{}',
    occurred_at TEXT NOT NULL
);
CREATE INDEX idx_audit_object ON audit_events(object_type, object_ref, occurred_at);
CREATE INDEX idx_audit_request ON audit_events(request_id);

CREATE TABLE jobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind TEXT NOT NULL,
    dedupe_key TEXT NOT NULL UNIQUE,
    payload TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('queued','running','retry','succeeded','failed')),
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    max_attempts INTEGER NOT NULL CHECK (max_attempts > 0),
    run_after TEXT NOT NULL,
    locked_at TEXT,
    last_error TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_jobs_due ON jobs(state, run_after, id);

CREATE TRIGGER sales_settlement_fk_guard
BEFORE UPDATE OF settlement_id ON sales
WHEN NEW.settlement_id IS NOT NULL
BEGIN
    SELECT CASE WHEN NOT EXISTS (SELECT 1 FROM settlements WHERE id = NEW.settlement_id)
        THEN RAISE(ABORT, 'settlement does not exist') END;
END;
