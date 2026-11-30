-- Feature 9: the organization's theme, one of the three built-in themes (C5,
-- section 12). Sunbeam is what every page has shown so far. Added themes (D7)
-- come in a later release.
ALTER TABLE organizations
    ADD COLUMN theme text NOT NULL DEFAULT 'sunbeam' CHECK (theme IN ('sunbeam', 'moonshadow', 'greystone')),
    ADD COLUMN theme_updated_by uuid REFERENCES accounts (id),
    ADD COLUMN theme_updated_at timestamptz;
