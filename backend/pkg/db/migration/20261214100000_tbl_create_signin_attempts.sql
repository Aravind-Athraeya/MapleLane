-- +goose Up
-- +goose StatementBegin

-- Sign-in throttling, moved off the account row and onto the email string.
--
-- 20261214090000 put failed_attempts and locked_until on `accounts`, and that
-- was a mistake of exactly the kind this feature spends most of its effort
-- avoiding. POST /sessions reports a wrong email and a wrong password in the
-- same words and, thanks to the decoy hash, in the same time — and then the
-- lockout gave the answer back. Ten wrong guesses against a registered address
-- returned 429, because there was a row to count them on; ten against an
-- unregistered one returned 401 for ever, because there was not. That is an
-- account-enumeration oracle with a fixed price of ten requests.
--
-- So the counter is keyed on the normalised email instead. An address nobody
-- has registered gets a row, counts up, locks at ten and answers 429 with the
-- same body and the same Retry-After as a registered one. The response stops
-- depending on whether the account exists, which is the only way the single
-- shared error message is worth anything.
--
-- There is deliberately NO foreign key to accounts. A foreign key is the whole
-- bug: this table's entire purpose is to track addresses that may not exist,
-- and a reference to accounts(email) would make an unregistered address
-- unstorable and reintroduce the difference in behaviour. It is not a child of
-- accounts; it is a record of what has been typed at the door.
CREATE TABLE signin_attempts (
    -- CITEXT, matching accounts.email, so "Foo@Example.com" and
    -- "foo@example.com" throttle as one address rather than as two tries each.
    -- The application normalises as well; this is the half psql cannot skip.
    email CITEXT PRIMARY KEY,

    -- Consecutive failures for this address, reset by any success. Ten of them
    -- lock it for fifteen minutes. argon2id makes each guess expensive and
    -- this makes the number of guesses small; neither works alone.
    failed_attempts INTEGER     NOT NULL DEFAULT 0,
    locked_until    TIMESTAMPTZ NULL,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT signin_attempts_failed_attempts_not_negative
        CHECK (failed_attempts >= 0),
    -- A hard ceiling on the key, because POST /sessions deliberately does not
    -- validate the shape of the email it is given — a 422 for a malformed
    -- address would be a second answer where the contract promises one. 254 is
    -- the RFC 5321 ceiling that sign-up already enforces, so anything longer
    -- could never be registered and has no business taking a row here. The
    -- handler refuses to key on a longer string, and this constraint is what
    -- makes that true for a direct psql session too.
    CONSTRAINT signin_attempts_email_bounded CHECK (length(email) <= 254)
);

COMMENT ON TABLE signin_attempts IS
    'Failed sign-in counters keyed on the email string, not on an account row, '
    'so that an unregistered address locks and answers 429 exactly like a '
    'registered one. Deliberately has no foreign key to accounts.';

-- The retention sweep in main.go walks this table by updated_at, deleting rows
-- that are idle and past their lock. Without that sweep the table is a free
-- write amplifier: one row per distinct address anybody has ever typed,
-- created by an unauthenticated request. With it, and with the bounded key
-- above, the steady state is bounded by how many distinct addresses an
-- attacker can send inside one retention window, each row a few hundred bytes.
CREATE INDEX signin_attempts_idle_idx ON signin_attempts (updated_at);

-- +goose StatementEnd

-- +goose StatementBegin

-- And the columns this replaces go, rather than staying as a second mechanism
-- nobody can tell is dead. Two lockout implementations where one is live is
-- how the next reader reintroduces the oracle: they would find the account
-- columns first, because that is where a lockout is usually kept.
--
-- Dropping them loses the per-account history — failed_attempts on an account
-- row survived a server restart and told an operator which accounts were being
-- guessed at, and the same count keyed on an email is now swept away an hour
-- after it goes idle. That is a real loss, accepted because an enumeration
-- oracle in the live path is worse than a thin audit trail, and because
-- anything that wants that history wants it in a log rather than in a column
-- the sign-in path writes on every wrong password.
ALTER TABLE accounts DROP COLUMN failed_attempts;
ALTER TABLE accounts DROP COLUMN locked_until;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE accounts
    ADD COLUMN failed_attempts INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN locked_until    TIMESTAMPTZ NULL;

ALTER TABLE accounts
    ADD CONSTRAINT accounts_failed_attempts_not_negative CHECK (failed_attempts >= 0);

-- The counters themselves are not carried back across. Only the rows whose
-- address matches an account could be, the rest would have nowhere to go, and
-- a rollback that half-restored a lockout state is worse than one that starts
-- everybody at zero: the worst case is that an attack in progress gets its ten
-- guesses again, which it would get fifteen minutes later anyway.
DROP TABLE signin_attempts;

-- +goose StatementEnd
