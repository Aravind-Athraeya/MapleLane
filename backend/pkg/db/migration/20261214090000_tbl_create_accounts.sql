-- +goose Up
-- +goose StatementBegin

-- Passwords, over the objection recorded in 20261213110000_tbl_create_auth.sql.
--
-- That migration argued that a password "would be the first piece of
-- identifying data the app ever collected, and the first thing it could leak".
-- Nothing has made that argument wrong. It has been overruled, because
-- accounts buy three things a device key cannot: a profile that survives a
-- lost phone, the same driver on two devices, and a way to reach a person.
--
-- So the job here is to contain the cost rather than to pretend it is gone.
-- Four things do the containing, and each is visible in the DDL below.
--
-- First, an account is not a driver. The email and the hash live in their own
-- table, and `drivers` gains no identity column. Every endpoint that serves
-- one driver's data to another — /nearby-drivers, drive sessions, signals,
-- footage — reads tables that have no path to this one. Another driver still
-- cannot learn who you are, because the rows they are served never touch the
-- table that knows. That is the privacy property stated as a join that does
-- not exist.
--
-- Second, the link is nullable and one-directional. A driver profile knows
-- nothing about its account; the account points at the driver. Deleting a
-- driver sets the link to NULL rather than cascading, so clearing a driving
-- history does not silently destroy the way back into the account.
--
-- Third, nothing reversible is stored. The password is an argon2id PHC string
-- and the refresh token is a SHA-256 digest. A dump of both tables lets nobody
-- sign in as anybody.
--
-- Fourth, the blast radius is bounded by lockout: failed_attempts and
-- locked_until below turn an online guessing attack into ten tries per
-- fifteen minutes per account.
--
-- What is still missing, and is a real gap rather than an oversight: there is
-- no email verification, so an address here is unproven, and no password
-- reset, so a forgotten password is an unrecoverable account.

-- Case-insensitive text, so "Foo@Example.com" and "foo@example.com" cannot
-- both be registered. The application normalises on the way in as well; this
-- is the half that a direct psql session cannot skip.
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE accounts (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         CITEXT      NOT NULL UNIQUE,
    -- The full PHC string, not a bare digest: it carries the algorithm, the
    -- version and the cost parameters, so those can be raised later and old
    -- hashes keep verifying under the parameters they were made with.
    password_hash TEXT        NOT NULL,
    -- Nullable, and ON DELETE SET NULL rather than CASCADE: an account may
    -- exist before a driving history does, and deleting a history is not a
    -- request to delete the account.
    driver_id     UUID        NULL REFERENCES drivers (id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at TIMESTAMPTZ NULL,

    -- Consecutive failures, reset by any success. Ten of them lock the
    -- account for fifteen minutes, which is the whole defence against online
    -- guessing: argon2id makes each guess expensive, and this makes the
    -- number of guesses small.
    failed_attempts INTEGER     NOT NULL DEFAULT 0,
    locked_until    TIMESTAMPTZ NULL,

    CONSTRAINT accounts_failed_attempts_not_negative CHECK (failed_attempts >= 0),
    -- A hash, never a password. Twelve characters would fit in this column;
    -- a PHC string cannot be shorter than its own prefix, so the shape check
    -- below catches a plaintext write from psql that no Go code would make.
    CONSTRAINT accounts_password_is_hashed CHECK (password_hash LIKE '$argon2id$%')
);

COMMENT ON TABLE accounts IS
    'Email and password hash, and nothing about driving. Deliberately '
    'separate from drivers so that no endpoint serving one driver to another '
    'has a join available to identity.';

COMMENT ON COLUMN accounts.password_hash IS
    'argon2id PHC string. Never selected into any struct that is serialised.';

-- One account per driver profile. The contract promises a 409 when a driver
-- is already linked elsewhere, and a partial unique index is what makes that
-- promise true under concurrency rather than only under a read-then-write.
CREATE UNIQUE INDEX accounts_driver_id_unique
    ON accounts (driver_id) WHERE driver_id IS NOT NULL;

-- +goose StatementEnd

-- +goose StatementBegin

-- Refresh tokens, stored as digests of tokens this table has never seen.
--
-- The token itself is 32 random bytes handed to the client once. Only its
-- SHA-256 is kept, so this table is useless to whoever steals it — unlike a
-- session table holding the session ids it hands out. SHA-256 and not argon2id
-- because the input is 256 bits of entropy rather than a human's choice: there
-- is no dictionary to grind, so a slow hash would buy nothing and would make
-- every refresh cost a password verification.
--
-- Rotation on every use is the other half. A presented token is revoked in the
-- same transaction that mints its replacement, so a stolen token is good once,
-- and the legitimate client's next refresh fails loudly rather than silently
-- sharing a session with a thief.
CREATE TABLE refresh_tokens (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    token_hash TEXT        NOT NULL UNIQUE,
    issued_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL,
    -- So a person can tell their own sessions apart when a "signed-in devices"
    -- screen exists. Free text from a header, so it is never interpreted and
    -- never used to make a decision.
    user_agent TEXT        NULL
);

-- Revocation sweeps and "log everything out" both walk one account's tokens.
CREATE INDEX refresh_tokens_account_idx ON refresh_tokens (account_id);
-- Expiry sweeps walk the whole table by date.
CREATE INDEX refresh_tokens_expiry_idx ON refresh_tokens (expires_at);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE refresh_tokens;
DROP TABLE accounts;
-- The citext extension is deliberately left in place. Dropping it would fail
-- or cascade if anything else has since used the type, and an unused extension
-- costs nothing.
-- +goose StatementEnd
