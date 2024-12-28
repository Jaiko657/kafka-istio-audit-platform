CREATE TABLE audit_events (
    tenant_id TEXT NOT NULL,
    event_id UUID NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    published_at TIMESTAMPTZ NULL,
    ingested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    service TEXT NOT NULL,
    env TEXT NOT NULL,
    "schema" TEXT NOT NULL,
    version INT NOT NULL,
    action_type TEXT NOT NULL,
    action_name TEXT NOT NULL,
    result TEXT NOT NULL,
    reason TEXT NULL,
    actor_type TEXT NULL,
    actor_id TEXT NULL,
    actor_ip INET NULL,
    user_agent TEXT NULL,
    resource_type TEXT NULL,
    resource_id TEXT NULL,
    parent_resource_type TEXT NULL,
    parent_resource_id TEXT NULL,
    trace_id TEXT NULL,
    correlation_id TEXT NULL,
    payload JSONB NOT NULL,
    UNIQUE (tenant_id, event_id, occurred_at)
) PARTITION BY RANGE (occurred_at);

CREATE TABLE audit_events_2026_02 PARTITION OF audit_events
    FOR VALUES FROM ('2026-02-01') TO ('2026-03-01');

CREATE TABLE audit_events_2026_03 PARTITION OF audit_events
    FOR VALUES FROM ('2026-03-01') TO ('2026-04-01');

CREATE TABLE audit_events_2026_04 PARTITION OF audit_events
    FOR VALUES FROM ('2026-04-01') TO ('2026-05-01');

CREATE INDEX idx_audit_events_tenant_time ON audit_events (tenant_id, occurred_at DESC, event_id DESC);
CREATE INDEX idx_audit_events_tenant_resource ON audit_events (tenant_id, resource_type, resource_id, occurred_at DESC);
CREATE INDEX idx_audit_events_tenant_actor ON audit_events (tenant_id, actor_type, actor_id, occurred_at DESC);
CREATE INDEX idx_audit_events_tenant_action ON audit_events (tenant_id, action_name, occurred_at DESC);

ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;

CREATE POLICY audit_events_tenant_policy ON audit_events
    USING (tenant_id = current_setting('app.tenant_id', true));
