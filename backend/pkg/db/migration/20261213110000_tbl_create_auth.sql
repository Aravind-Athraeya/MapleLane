-- +goose Up
-- +goose StatementBegin

-- Device keys, not passwords.
--
-- This service has no identity to authenticate: no email, no password, no
-- phone number. "Log in" is the wrong frame. What a caller actually needs to
-- prove is that they are the same anonymous client that created this profile,
-- which makes a password exactly the wrong instrument — it would be the first
-- piece of identifying data the app ever collected, and the first thing it
-- could leak.
--
-- Instead the client generates an Ed25519 keypair in the phone's secure
-- element on first launch and registers the public half here. The private half
-- never leaves the device and is not extractable from it. There is nothing to
-- reset, nothing to phish, and revoking access is deleting one row.
ALTER TABLE drivers ADD COLUMN public_key TEXT;

COMMENT ON COLUMN drivers.public_key IS
    'Base64 Ed25519 public key for this driver''s device. NULL for profiles '
    'created before enrolment, which is every profile while auth mode is off.';

-- +goose StatementEnd

-- +goose StatementBegin

-- A one-shot nonce proving possession of the private key.
--
-- Stored rather than stateless so that a nonce can be *consumed*: a signature
-- replayed by somebody who captured it is useless once the row is gone. A
-- stateless challenge signed by the server would be simpler and would permit
-- exactly that replay for its whole validity window.
CREATE TABLE auth_challenges (
    nonce      TEXT PRIMARY KEY,
    driver_id  UUID        NOT NULL REFERENCES drivers (id) ON DELETE CASCADE,
    issued_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Short: a challenge exists only long enough to round-trip to a phone.
    expires_at TIMESTAMPTZ NOT NULL DEFAULT now() + INTERVAL '2 minutes'
);

CREATE INDEX auth_challenges_expiry_idx ON auth_challenges (expires_at);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE auth_challenges;
ALTER TABLE drivers DROP COLUMN public_key;
-- +goose StatementEnd
