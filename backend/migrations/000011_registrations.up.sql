-- Phase 3: Register for event (16B.2 feature 6; screens 1, 2, 6, S4). One
-- entry per attempt; a person has three attempts, and the third decline or
-- cancellation is final (owner's ruling of November 29, 2026).
CREATE TABLE registrations (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id  uuid NOT NULL REFERENCES organizations (id),
    event_id         uuid NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    account_id       uuid NOT NULL REFERENCES accounts (id),
    status           text NOT NULL CHECK (status IN ('pending', 'approved', 'declined', 'cancelled')),
    sent_at          timestamptz NOT NULL DEFAULT now(),
    decided_by       uuid REFERENCES accounts (id),
    decided_position text,
    decided_at       timestamptz,
    cancelled_at     timestamptz
);
-- One waiting or approved registration per person and event.
CREATE UNIQUE INDEX registrations_one_live ON registrations (event_id, account_id) WHERE status IN ('pending', 'approved');
CREATE INDEX registrations_event ON registrations (organization_id, event_id);
CREATE INDEX registrations_account ON registrations (organization_id, account_id);
