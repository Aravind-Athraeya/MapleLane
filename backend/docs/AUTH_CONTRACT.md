# Email and password accounts — the contract

One document, three implementations. The backend, iOS and Android were built
against this text in parallel; if an app and the service disagree, this is
what they were both supposed to say.

## Why this exists, and what it costs

`20261213110000_tbl_create_auth.sql` argues against passwords in so many
words: *"a password would be the first piece of identifying data the app ever
collected, and the first thing it could leak."* That reasoning has not become
wrong. It has been overruled, deliberately, because accounts buy things device
keys cannot — a profile that survives a lost phone, the same driver on two
devices, and a way to reach a user.

So the job is to contain the cost rather than pretend it is not there.

**An account is not a driver.** They are separate tables with a nullable link.
`accounts` holds the email and the password hash and nothing else about
driving. `drivers` holds the driving history and gains no identity column.
Nothing that serves other drivers — `/nearby-drivers`, drive sessions,
signals, footage — reads the accounts table or can.

That keeps the property that actually protects people: **another driver still
cannot learn who you are, because the data they are served never touches the
table that knows.** The privacy tests that grep responses for identity fields
continue to pass, and they now cover a real boundary rather than an absence.

Device-key enrolment stays. It is not replaced. A driver may have a device
key, an account, or both, and `MAPLELANE_AUTH_MODE` still governs whether any
of it is enforced.

## Storage

```
accounts
  id              UUID PK
  email           CITEXT UNIQUE NOT NULL   -- case-insensitive, normalised
  password_hash   TEXT NOT NULL            -- argon2id, full PHC string
  driver_id       UUID NULL REFERENCES drivers(id) ON DELETE SET NULL
  created_at      TIMESTAMPTZ
  updated_at      TIMESTAMPTZ
  last_login_at   TIMESTAMPTZ NULL

signin_attempts
  email           CITEXT PK                -- the address tried, not an account
  failed_attempts INTEGER NOT NULL DEFAULT 0
  locked_until    TIMESTAMPTZ NULL
  updated_at      TIMESTAMPTZ

refresh_tokens
  id          UUID PK
  account_id  UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE
  token_hash  TEXT NOT NULL UNIQUE   -- SHA-256 of the opaque token, never the token
  issued_at   TIMESTAMPTZ
  expires_at  TIMESTAMPTZ
  revoked_at  TIMESTAMPTZ NULL
  user_agent  TEXT NULL              -- so a person can tell their sessions apart
```

Rules that are not negotiable:

- **argon2id**, not bcrypt and never SHA-anything. Parameters stored in the
  PHC string so they can be raised later without invalidating old hashes.
- The refresh token is **opaque random bytes**, returned once and stored only
  as a SHA-256 hash. A dump of this table does not let anyone log in.
- The password hash is never selected into any struct that is serialised.
- Email is compared case-insensitively and stored trimmed and lowercased.
- Sign-in throttling is keyed on the **email string**, in `signin_attempts`,
  and never on the account row. That table has no foreign key to `accounts`
  on purpose: its whole job is to count attempts against addresses that may
  not exist, so that an unregistered address locks and answers `429` exactly
  as a registered one does. A counter on the account row made ten wrong
  guesses answer `429` for a registered address and `401` for an unregistered
  one, which is an enumeration oracle costing ten requests. `accounts` no
  longer carries `failed_attempts` or `locked_until`, so there is no second
  mechanism to mistake for the live one.
- `signin_attempts` is swept: rows idle for an hour and no longer locked are
  deleted by the retention sweeper. Anybody can add a row to it without
  authenticating, so without that sweep it is a free write amplifier. Rows
  inside a live lock are never swept, because deleting one would end the
  lockout early.

## Endpoints

All under `/api/v1`. All bodies JSON. Errors use the existing `httpx` envelope:
`{"code": "...", "message": "..."}`.

### `POST /accounts` — sign up

```json
{ "email": "someone@example.com", "password": "at least twelve characters" }
```

`201` →
```json
{
  "account_id": "uuid",
  "driver_id": null,
  "access_token": "jwt",
  "refresh_token": "opaque",
  "expires_at": "2026-12-14T12:00:00Z"
}
```

- `422 validation_failed` — malformed email, or password shorter than 12.
- `409 conflict` — email already registered.

### `POST /sessions` — sign in

```json
{ "email": "someone@example.com", "password": "..." }
```

`200` → same body as sign-up.

- `401 unauthorized` — wrong email **or** wrong password. One message for both:
  `"That email and password do not match."` Telling the two apart tells an
  attacker which half to keep.
- `429 rate_limited` — too many failures. After 10 consecutive failures the
  **email address** locks for 15 minutes; `signin_attempts.locked_until`
  drives it, and a correct password during the lock still fails. The lock is
  on the address and not on the account, so an address nobody has registered
  locks too, and its `429` — status, body and `Retry-After` — is identical.
  The refusal says "that address" rather than "this account": a message
  naming an account would confirm in words what the status code is arranged
  not to confirm. A locked request is refused from `signin_attempts` alone,
  before `accounts` is read at all, which is what makes the two cases
  identical rather than merely similar.

### `POST /sessions/refresh`

```json
{ "refresh_token": "opaque" }
```

`200` → a new access token **and a new refresh token**. The presented token is
revoked in the same transaction. Rotation on every use means a stolen refresh
token is good once, and its reuse is detectable.

- `401 unauthorized` — unknown, expired or already-revoked token.

### `DELETE /sessions` — sign out

Authenticated. Revokes the refresh token in the body, or all of the account's
tokens when the body is empty. `204`.

### `GET /accounts/me`

Authenticated. `200` →
```json
{ "account_id": "uuid", "email": "someone@example.com",
  "driver_id": "uuid or null", "created_at": "...", "last_login_at": "..." }
```

### `PUT /accounts/me/password`

Authenticated.
```json
{ "current_password": "...", "new_password": "..." }
```
`204`. Revokes every refresh token for the account — changing a password is
how somebody responds to a suspected compromise, and it has to actually log
the other device out.

- `401 unauthorized` — `current_password` wrong.

### `PUT /accounts/me/driver`

Authenticated. Links the signed-in account to a driver profile.
```json
{ "driver_id": "uuid" }
```
`204`. `409` if that driver is already linked to another account.

## Tokens

- **Access token**: the existing HS256 JWT from `pkg/auth`, subject = account
  id, `aud` = `account` so it cannot be confused with a device-key token.
  Lifetime from `auth.token_ttl` (default 1h).
- **Refresh token**: 32 random bytes, base64url. Lifetime 30 days.

## What the apps must do

- Store the refresh token in the **iOS Keychain** / **Android EncryptedSharedPreferences**.
  Never `UserDefaults`, never plain `SharedPreferences`.
- Keep the access token in memory only.
- On a `401` from any endpoint, try refresh once, then sign out.
- Never log either token, and never put a password in a log line or a crash report.

## What this does not do

Not in scope, and each is a real gap worth naming rather than discovering:

- **No email verification.** Anybody can sign up as anybody's address. Fine for
  development, not for production — the address is unproven until a link is
  clicked.
- **No password reset.** There is no mail sender, so a forgotten password is an
  unrecoverable account today.
- **No OAuth / Sign in with Apple.** Apple requires Sign in with Apple on apps
  that offer third-party sign-in; it does not apply yet, and will the moment a
  Google or Facebook button appears.

## Known gaps

These are live in the implementation, were found rather than assumed, and are
being left alone deliberately. Each is here so that the next person reads it
before discovering it.

**Sign-up is still a one-request enumeration oracle.** `POST /accounts` answers
`409` when an address is already registered. That hands an attacker in a single
request exactly what keying the sign-in lockout on the address costs them ten
requests to learn. It cannot be fixed without email verification: an account
creation that quietly succeeded for an address somebody else already holds
would sign the app into a screen belonging to a stranger, and one that quietly
did nothing would leave the app signed out with no explanation. So the lockout
fix does not close enumeration; it closes the sign-in half of it, and only pays
off fully once there is a verification mail to answer a duplicate sign-up with
instead of a `409`. Nobody should read the throttle table as meaning that
addresses are private.

**`PUT /accounts/me/driver` proves nothing.** A caller names any `driver_id`
and claims it; there is nothing to prove ownership with, because a profile
created before accounts existed has no secret except its id, and the id is what
is being presented. Driver ids are UUIDs returned only to whoever created them,
so the exposure is roughly the pre-existing one at device-key enrolment rather
than a new class of thing. What is new is that it is permanent: a device key
can be re-enrolled, and the partial unique index on `driver_id` means a profile
can be claimed exactly once, by whoever gets there first. The trade was taken
knowingly, since the alternative is stranding every driving history created
before this feature.

**`auth.token_ttl` is honoured by account tokens and ignored by device tokens.**
`Signer.IssueFor` takes the configured lifetime, which is where account access
tokens get theirs; `Signer.Issue`, which device enrolment uses, hard-codes 24
hours through the `TokenLifetime` constant. So the same setting governs one kind of token and silently does nothing
to the other. This predates accounts and was not introduced by them, and it is
left as it is rather than quietly changed, because shortening device-token
lifetimes to match the one-hour default would log out every enrolled phone that
cannot yet refresh.
