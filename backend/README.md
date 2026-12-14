# Maple Lane backend

The service that decides.

Scoring, validation, collision severity and the Drive advisory used to be
computed twice — once in Swift, once in Kotlin. Two copies of a provisional
weighting is two chances to drift, and recalibrating it meant two app releases
and waiting for users to update. They are computed here now, and the apps
render what this returns.

Go 1.24, chi, Postgres, goose, Swagger. The layout and conventions follow
[Brahmi](https://github.com/Aravind-Athraeya/Brahmi), the risk engine this is a
sibling of — same `pkg/<domain>/{handler,routes}.go` shape, same
`RegisterRoutes(r, db)` signature, same `swaggo/http-swagger` setup, same goose
migration directory.

## Configuration

Settings live in [`config/`](config/) and are resolved in one place,
[`pkg/config`](pkg/config). Three layers, each overriding the one before:

1. `config/config.yaml` — what is true everywhere.
2. `config/config.<environment>.yaml` — only the keys that differ, selected
   by `MAPLELANE_ENV` (`development`, `staging`, `production`; development
   by default).
3. Environment variables — `db.host` is `MAPLELANE_DB_HOST`,
   `storage.local_path` is `MAPLELANE_STORAGE_LOCAL_PATH`. Every variable
   that worked before this package existed still works.

So changing a deployment is editing a YAML file and restarting.

```bash
MAPLELANE_ENV=staging make run           # the staging overlay
MAPLELANE_MAPS_RENDERER=google make run  # one key, no file edit
```

**No secrets in the files.** `db.password`, `auth.secret` and
`google.maps_key` come from the environment alone, and
`TestNoSecretsInConfigFiles` fails the build if one appears in YAML —
config files are committed, baked into images and pasted into bug reports.

The service refuses to start rather than start wrong. A misspelt mode is an
error, not a silent default; `auth.mode=off` is rejected outright in
production; `routing.mode=google` with no key fails at boot rather than on
the first driver's request. One line at startup says what is live, with no
secret in it:

```
maplelane: env=development port=8080 db=localhost/maplelane auth=off \
           storage=local routing=local maps=schematic sweep=30s
```

### Which map the apps draw

`maps.ios_renderer` and `maps.android_renderer` are the settings the service
does not use itself. They are served to the clients at
`GET /api/v1/client-config?platform=ios|android`, so switching map vendor is
a restart rather than two app-store releases — the same argument as the
scoring model.

Per platform, because the platforms do not have the same options:

| Value | iOS | Android |
|---|---|---|
| `schematic` | ✓ | ✓ | 
| `apple` | ✓ free, keyless | — MapKit does not exist here |
| `osm` | ✓ | ✓ |
| `google` | ✓ SDK pinned to 8.3.1 | ✓ |

A caller that does not send a platform gets `schematic`, which needs no
vendor and no key — the only answer that is right whoever is asking.

### The pairing rule

The renderer is a separate decision from `routing.mode`, and the two are
**not independent**. Google's terms restrict displaying Google Maps content —
a Routes API route included — on a non-Google map. So:

| Routes | Map | |
|---|---|---|
| `google` | `google` | fine |
| `google` | `apple` or `osm` | **refused at startup** |
| `osrm` | anything | fine — OSM data is ODbL, attribution required |
| `local` | anything | fine — straight lines are ours |

The refusal is not a judgement about the terms; it is a refusal to make that
judgement silently. `maps.allow_mixed_vendors: true` overrides it, and says
in one line that someone read the terms and decided.

If you want MapKit on iOS, `routing.mode: osrm` is the clean way to have it.

## Running it

The defaults already match a local Homebrew Postgres, so there is usually
nothing to configure.

```bash
brew services start postgresql@15
createdb maplelane
make tools      # swag and goose
make migrate    # schema and seed data
make run
```

Then open <http://localhost:8080/swagger/index.html>.

```bash
make test       # every test, no database required
make vet
make swagger    # regenerate docs/ after changing an annotation
```

`docker-compose up --build` also works, but is not what this was developed
against: Docker Desktop on a 2015 Intel Mac running macOS 12 is more trouble
than it buys.

## What the apps no longer decide

| Decision | Was | Is now |
|---|---|---|
| Road score, band, breakdown | `RoadScore.swift` **and** `RoadScore.kt` | `pkg/domain/score.go` |
| Driving history validation | Both clients | `pkg/domain/history.go`, plus CHECK constraints |
| Hotspot severity, peak window | Both clients | `pkg/domain/hotspot.go` |
| "Most dangerous first" ordering | Both clients | `pkg/domain/hotspot.go` |
| Which Drive advisory wins | Both clients | `pkg/domain/situation.go` |
| Advisory wording | Both clients | `pkg/domain/situation.go` |
| Whether a driver is "immediate" | Both clients | `pkg/domain/nearby.go` |
| Band assignment for other drivers | Hardcoded in fixtures | Derived from stored history |

The apps still own what is genuinely theirs: lane rendering, map projection,
distance labels, and which side of the screen a driver appears on.

## Endpoints

Base path `/api/v1`. Full detail, with request and response schemas, is in the
Swagger UI — it is generated from the handler annotations, so it cannot drift
from the code.

| Method | Path | What it does |
|---|---|---|
| `POST` | `/drivers` | Create a profile, get back the computed score |
| `GET` | `/drivers/{id}` | A profile, score recomputed from the stored history |
| `PUT` | `/drivers/{id}` | Replace the history, keep the identity |
| `DELETE` | `/drivers/{id}` | Remove the profile and any broadcast position |
| `POST` | `/score-preview` | Score a history **without storing it** |
| `GET` | `/scoring-model` | The weighting itself, so clients stop hardcoding it |
| `GET` | `/nearby-drivers` | Other drivers: bands only, never scores |
| `GET` | `/hotspots` | Every hotspot, most dangerous first |
| `GET` | `/hotspots/near` | Hotspots within a radius, each with its distance |
| `GET` | `/drive-situation` | Lanes, nearest hotspot, and the one advisory that wins |
| `GET` | `/healthz` | Service and database health |
| `POST` | `/auth/device-key` | Enrol a device public key |
| `POST` | `/auth/challenge` | Get a nonce to sign |
| `POST` | `/auth/token` | Exchange a signed nonce for a token |
| `POST` | `/drive-sessions` | Start a drive, mint a pseudonym |
| `GET` | `/drive-sessions/{id}` | Confirm a session is still live |
| `PUT` | `/drive-sessions/{id}/position` | Broadcast where you are |
| `DELETE` | `/drive-sessions/{id}` | End a drive, retire the pseudonym |

Two of those deserve a note.

**`/score-preview`** exists because Profile shows the number moving as you
answer. That used to be local arithmetic; with the model server-side the
alternative was no number until you press Save, which is a worse screen. So the
service offers the calculation without the side effect — same weighting, same
code path, nothing written. A test asserts it never touches the database.

**`/scoring-model`** publishes the weighting so the band scale on Profile is
drawn from live values rather than constants compiled into an app. The
boundaries are provisional; an app that hardcodes them is wrong the day after
they change and stays wrong until everyone updates.

## Footage storage: two modes

Footage blobs go to local disk by default, and to S3 when there is an account
to put them in. One interface, two drivers, chosen by config.

```bash
# the default — nothing to configure, nothing to pay for
MAPLELANE_STORAGE_MODE=local
MAPLELANE_STORAGE_LOCAL_PATH=var/footage   # inside this folder, gitignored

# when there is an AWS account
MAPLELANE_STORAGE_MODE=s3
MAPLELANE_S3_BUCKET=maplelane-footage
MAPLELANE_S3_REGION=ca-central-1
```

Three things worth knowing:

- **Every blob is ciphertext.** The phone seals each segment before upload, so
  neither driver can read what it holds and neither needs to. That is why the
  swap is a config change rather than a privacy decision — the store is a dumb
  shelf either way.
- **An unknown mode refuses to start.** A typo that quietly wrote development
  footage to a production bucket, or the other way round, is worth failing
  over. `blob`, `S3`, `aws` and `disk` are all rejected by name.
- **AWS credentials are not read from this service's settings.** They come
  from the standard chain — environment, `~/.aws/credentials`, instance role —
  because a service that invents its own credential mechanism is one that ends
  up with keys in a `.env` file somebody commits.

The local driver is a real implementation, not a stub: atomic writes so a
dropped upload cannot leave a half-written file that later reads as valid
footage, prefix listing, empty-directory pruning, and `0700`/`0600` modes
because a directory listing alone says who drove and when.

`MAPLELANE_S3_ENDPOINT` points the S3 driver at MinIO or LocalStack and
switches on path-style addressing, which those servers need.

The storage tests are written against the interface, so the day there is a
bucket the S3 driver is covered by exactly the same cases:

```bash
MAPLELANE_S3_TEST_BUCKET=maplelane-test go test ./pkg/storage/
```

Without that variable the S3 case skips, so `make test` stays offline and free.

## Authentication

Switched **off** by default, and wired through every route so it can be
switched on without touching a handler.

```bash
MAPLELANE_AUTH_MODE=required \
MAPLELANE_AUTH_SECRET=<at least 32 bytes> make run
```

There are no passwords here, and there is nowhere to put one: the service
collects no identity, so "log in" is the wrong frame. What a caller proves is
that it is the same anonymous client that created a profile. The phone
generates an Ed25519 keypair in its secure element, registers the public half,
signs a one-shot challenge, and gets a 24-hour token whose only claim is a
driver id. Nothing to phish, nothing to reset, and revoking a device is
replacing one column.

Three details that are easy to get wrong and are tested:

- **The authorization checks are not gated by the mode.** `GET /drivers/{id}`
  asks `auth.MayActAs` in both modes; with auth off the middleware supplies
  the claimed driver so it passes. That is the difference between auth that
  ships and auth that rots next to the code it was meant to protect.
- **An unrecognised `MAPLELANE_AUTH_MODE` means `required`.** A typo in
  deployment config must not silently disable authentication.
- **First enrolment is open; replacing a key is not.** It has to be open, or
  there is no way in — a token needs a key and a key would need a token. Once
  a key exists, replacing it requires proving you hold the current one, which
  is what stops the obvious takeover. A re-enrolment attempt without a token
  gets a 403.

What this closes: today anyone who guesses a driver UUID can read, overwrite
or delete that profile.

## Privacy, enforced at the boundary

The product rests on one promise: you never learn another driver's exact score.

On iOS and Android that was enforced by the type system — `NearbyDriver`
carried a band and no score. That is a real guarantee, but it only ever binds
*that build of that app*. A modified client could have rendered any field the
server chose to send.

Here it is enforced at the wire. `NearbyDriverResponse` has no score field, so
the number is never serialised, and no client — modified, malicious or merely
old — can display what it never received.

Three layers of test hold that:

- `pkg/domain/privacy_test.go` reflects over `NearbyDriver` and fails if a
  forbidden field appears.
- `pkg/nearby/privacy_test.go` serialises a response for a driver who scores
  100 and fails if `100` appears anywhere in the JSON. It also asserts that
  `nearby.Store` has no method returning a `domain.Driver` — a method that
  could would be a method someone could wire to a handler by mistake.
- `pkg/nearby/handler_test.go` and `pkg/drive/handler_test.go` drive the real
  endpoints and grep the actual response body.

The schema helps too. `drivers` has no column for a name, licence number,
plate or vehicle — the service cannot leak what it has nowhere to put. And
`driver_positions` has no band column: the band served to other drivers is
derived by joining to `drivers` and scoring that history, so a position cannot
claim experience its owner has not earned. The client fixtures used to store a
band next to a licence class with nothing keeping the two honest.

## Layout

```
main.go              Composition root, router, Swagger, graceful shutdown
pkg/
  domain/            The business rules. Imports nothing but the standard library
  db/                Connection, goose migrations, seed data
  drivers/           Your own profile: handler, routes, store
  nearby/            Everyone else. The privacy boundary
  hotspots/          Collision history
  drive/             The glanceable screen: one call, one answer
  httpx/             JSON helpers and the error envelope
docs/                Generated by swag. Do not edit
```

`pkg/domain` imports only the standard library, exactly as `Sources/Domain`
does on iOS and `:domain` does on Android. That is the same one rule in a third
language: dependencies point inward, and the business is expressible without
mentioning HTTP or SQL.

This is one place the service deliberately differs from Brahmi, which puts its
logic in handlers alongside SQLBoiler calls. Here the handlers are about
transport and the domain is about the product, which is what makes the 88 tests
run in about a second with no database.

### Two deliberate deviations from Brahmi

**No SQLBoiler.** `sqlboiler.toml` is present, but nothing is generated from
it. Four tables and a handful of short queries do not justify several thousand
lines of generated ORM code; the queries are hand-written in each package's
`store.go`. Revisit if the schema grows — do not assume.

**A typed error envelope** rather than bare strings from `http.Error`. The apps
need to tell a validation failure from a server fault without parsing prose:
Profile shows the service's sentence to the driver when `code` is
`validation_failed`, and shows its own copy otherwise.

That distinction turned out to matter more than expected. A stored row that
fails validation is *not* a caller's mistake — it is this service's bug, and
echoing its detail back would leak row content. `domain.ErrCorruptRow` is
separate for that reason, and maps to 500 with the detail going to the log.
A handler test caught the original version doing the wrong thing.

## Tests

222 tests, no database and no network required.

| Package | Covers |
|---|---|
| `config` | That a clean checkout starts, that the environment beats the file, that a secret bound only by environment is still read, and that no secret is in YAML |
| `domain` | Scoring, validation, severity, peak windows, the advisory priority rule, distance maths, privacy |
| `db` | The seed migration: coordinates are in Hamilton, pins do not overlap, shares are fractions |
| `drivers` | Create/read/update/delete over HTTP, status codes, score preview, scoring model |
| `nearby` | The privacy boundary over HTTP, radius filtering, ordering, corrupt rows |
| `hotspots` | Derived figures, placeholder flagging, danger ordering, distance |
| `drive` | Which advisory wins, lane grouping, and no scores anywhere in the response |

The handler tests use `go-sqlmock`, which implements `database/sql`, so they
exercise the real router, handler, store and encoder — everything except
Postgres.

Three figures are pinned identically in Go, Swift and Kotlin, so a drift
between client and server is caught by whichever suite runs first:

- the worked example scores **62**, which is Building
- Mount Hope to Upper James & Rymal is **5696 m**
- that hotspot's peak window is **16:00–18:00 with 11 collisions**

## Still invented

**Every collision figure this service returns is a placeholder.** The
intersections are real Hamilton locations and the hourly distribution matches
the real weekday afternoon peak, but the counts are not official records.

What is new in v0.3.0 is that this is now machine-readable rather than a
paragraph in a README: every hotspot carries `is_placeholder`, and a real
import can flip rows one at a time so the disclaimer disappears exactly where
it stops being true.

Replacing the seed is now a migration and a deploy. Both apps see real data
with no release and no waiting for users to update — which is the whole reason
the collision half moved here first.
