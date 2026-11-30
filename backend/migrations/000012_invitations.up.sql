-- Phase 3: invitations (4A.11; D6). Two types: to join an event, and to set
-- up an organization member account. A link works until it is accepted and
-- expires after 7 days (8A.2). An invitation never counts toward the limit.
CREATE TABLE invitations (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id   uuid NOT NULL REFERENCES organizations (id),
    kind              text NOT NULL CHECK (kind IN ('join_event', 'account')),
    event_id          uuid REFERENCES events (id) ON DELETE CASCADE,
    sent_by           uuid NOT NULL REFERENCES accounts (id),
    recipient_account uuid REFERENCES accounts (id),
    email             text NOT NULL,
    token_hash        text NOT NULL UNIQUE,
    created_at        timestamptz NOT NULL DEFAULT now(),
    expires_at        timestamptz NOT NULL,
    accepted_by       uuid REFERENCES accounts (id),
    accepted_at       timestamptz,
    -- Set once the invitee is registered for the event, which may wait until
    -- registration opens (4A.11).
    registered_at     timestamptz,
    CHECK ((kind = 'join_event') = (event_id IS NOT NULL))
);
CREATE INDEX invitations_event ON invitations (organization_id, event_id);
