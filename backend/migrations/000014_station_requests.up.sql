-- Feature 11: joining a station with approval (5B.6, 5B.7; screens 7, 8, 9).
-- The event-level approval checkbox and how long a waiting sign-up lasts
-- before it lapses, both set by the event board; the default is 5 days.
ALTER TABLE events
    ADD COLUMN stations_need_approval boolean NOT NULL DEFAULT false,
    ADD COLUMN signup_lapse_days integer NOT NULL DEFAULT 5 CHECK (signup_lapse_days BETWEEN 1 AND 60);

-- A request to join a station that requires approval. It holds no spot
-- (5B.6). Decided by the Station Chair.
CREATE TABLE station_requests (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    station_id      uuid NOT NULL REFERENCES stations (id) ON DELETE CASCADE,
    account_id      uuid NOT NULL REFERENCES accounts (id),
    status          text NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'approved', 'declined', 'lapsed', 'withdrawn')),
    reason          text,
    sent_at         timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    decided_by      uuid REFERENCES accounts (id),
    decided_at      timestamptz
);
CREATE UNIQUE INDEX station_requests_one_waiting ON station_requests (station_id, account_id) WHERE status = 'pending';
CREATE INDEX station_requests_station ON station_requests (station_id, sent_at);
