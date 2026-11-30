-- Phase 3: stations and their spots (16B.2 feature 7; 5B, 5C, 5F; screens 1,
-- 3, 4, S3, S5, D3, D4). The event's limit on participants is derived from its
-- stations' spots (5G.1, owner's ruling of November 29, 2026).
CREATE TABLE stations (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id  uuid NOT NULL REFERENCES organizations (id),
    event_id         uuid NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    name             text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    description      text,
    -- Capacity includes the Station Chair (section 5, 5C.1).
    capacity         integer NOT NULL CHECK (capacity >= 1),
    -- Join with approval comes in a later release (16B.2 feature 11).
    join_mode        text NOT NULL DEFAULT 'at_once' CHECK (join_mode IN ('at_once', 'with_approval')),
    -- With no Station Chair the station is closed (5B.1).
    chair_account_id uuid REFERENCES accounts (id),
    created_by       uuid NOT NULL REFERENCES accounts (id),
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX stations_event ON stations (organization_id, event_id);
CREATE UNIQUE INDEX stations_name ON stations (event_id, lower(name));

-- The people in a station, the Station Chair included: the chair holds a spot.
CREATE TABLE station_members (
    station_id      uuid NOT NULL REFERENCES stations (id) ON DELETE CASCADE,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    account_id      uuid NOT NULL REFERENCES accounts (id),
    added_by        uuid NOT NULL REFERENCES accounts (id),
    joined_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (station_id, account_id)
);
CREATE INDEX station_members_account ON station_members (organization_id, account_id);
