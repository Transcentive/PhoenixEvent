-- Filling a vacant Station Chair seat (5D.3, owner's rulings of December 3,
-- 2026): offers made in PhoenixEvent, first to the station's members one at a
-- time, then to the event's other participants, who may also volunteer; and
-- elections among the station's members, recorded or voted.

-- When the seat last became vacant; offers and elections count from it.
ALTER TABLE stations ADD COLUMN chair_vacated_at timestamptz;

CREATE TABLE station_chair_offers (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    station_id      uuid NOT NULL REFERENCES stations (id) ON DELETE CASCADE,
    account_id      uuid NOT NULL REFERENCES accounts (id),
    -- offer: made by an officer; volunteer: asked for by a participant.
    kind            text NOT NULL CHECK (kind IN ('offer', 'volunteer')),
    status          text NOT NULL CHECK (status IN ('pending', 'accepted', 'declined', 'withdrawn', 'closed')),
    made_by         uuid NOT NULL REFERENCES accounts (id),
    made_at         timestamptz NOT NULL DEFAULT now(),
    answered_at     timestamptz
);
-- At most one officer's offer waits for an answer at a time.
CREATE UNIQUE INDEX station_chair_offers_one ON station_chair_offers (station_id) WHERE kind = 'offer' AND status = 'pending';
CREATE INDEX station_chair_offers_station ON station_chair_offers (organization_id, station_id);

CREATE TABLE station_chair_elections (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    station_id      uuid NOT NULL REFERENCES stations (id) ON DELETE CASCADE,
    status          text NOT NULL CHECK (status IN ('open', 'elected', 'tied', 'cancelled')),
    started_by      uuid NOT NULL REFERENCES accounts (id),
    started_at      timestamptz NOT NULL DEFAULT now(),
    closed_by       uuid REFERENCES accounts (id),
    closed_at       timestamptz,
    elected         uuid REFERENCES accounts (id)
);
CREATE UNIQUE INDEX station_chair_elections_one ON station_chair_elections (station_id) WHERE status = 'open';

CREATE TABLE station_chair_votes (
    election_id uuid NOT NULL REFERENCES station_chair_elections (id) ON DELETE CASCADE,
    voter       uuid NOT NULL REFERENCES accounts (id),
    candidate   uuid NOT NULL REFERENCES accounts (id),
    cast_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (election_id, voter)
);
