CREATE TABLE IF NOT EXISTS metrics (
    name TEXT NOT NULL,
    type TEXT NOT NULL CHECK (type IN ('gauge', 'counter')),
    gauge_value DOUBLE PRECISION,
    counter_value BIGINT,
    PRIMARY KEY (name, type),
    CHECK (
        (type = 'gauge' AND gauge_value IS NOT NULL AND counter_value IS NULL) OR
        (type = 'counter' AND counter_value IS NOT NULL AND gauge_value IS NULL)
    )
);

CREATE TABLE IF NOT EXISTS schema_migrations (
    version BIGINT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO schema_migrations (version) VALUES (1) ON CONFLICT DO NOTHING;
