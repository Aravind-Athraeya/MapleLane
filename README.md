# Maple Lane

Roads repeat themselves. The same intersections, the same hours, the same
mistakes. Maple Lane makes that history visible before you drive into it, and
lets drivers tell each other how much practice they have had.

It is two things on top of a map:

1. **Collision history** for the roads you actually drive. Not how busy a road
   is, which every map app already shows, but how often people crash on it and
   when.
2. **A digital learner plate.** Britain and Australia put an L on the back of
   the car. It helps everyone: experienced drivers leave more room, and the
   learner is forgiven for the mistakes learners make. Ontario has graduated
   licensing but no visible signal. Maple Lane is that plate, made mutual.

## Repository layout

| Path | What it holds |
|---|---|
| [`backend/`](backend/) | The Go service. chi, Postgres, Swagger, Viper config, 222 tests |
| [`ios/`](ios/) | The iOS app. SwiftUI, Clean Architecture, 64 tests |
| [`android/`](android/) | The Android app. Jetpack Compose, three Gradle modules, 47 tests |

Start with [`backend/README.md`](backend/README.md) — as of v0.3.0 it is where
the product's decisions live. [`ios/ARCHITECTURE.md`](ios/ARCHITECTURE.md)
covers how the client layering works and why;
[`android/README.md`](android/README.md) covers where the two apps differ.

## v0.4.0: the drive

v0.3.0 moved the thinking to the service. v0.4.0 adds the things that only
make sense while the car is actually moving, and the privacy work that each
of them needed before it could ship.

**A drive session, not an account.** Starting a drive mints a pseudonym that
expires in four hours. Other drivers see "the silver sedan", never an id that
means anything tomorrow. This replaced a stable driver UUID on the wire: a
follower never needs to know *who* you are, only that today's car is
yesterday's car, so a constant handle is a tracking handle however it is
encrypted. Rotating it per drive is the fix; nothing else was.

**Dash cam, with nothing kept.** The phone uploads five-minute segments
continuously and the service keeps the last three — fifteen minutes, rolling.
A fourth arriving deletes the oldest, bytes and row together. There is no
permanent history, which is the point: footage that is never retained cannot
be subpoenaed, breached or sold.

The exception is the one that matters. A rolling delete would erase a
collision fifteen minutes after it happened, and a phone destroyed in that
collision stops uploading at exactly the moment its last segments become
evidence. So silence is the crash signal: if a drive goes quiet mid-session,
its footage is pinned rather than swept, and kept for 72 hours.

**Maps are four renderers, chosen per platform.** `maps.ios_renderer` and
`maps.android_renderer` are served to the apps at `/client-config`, so
switching vendor is a restart rather than two app-store releases. Per
platform because the options differ: MapKit is free and keyless but exists
only on iOS, where the Google SDK is pinned to 8.3.1 — the last release
that builds with Xcode 14.

The renderer and the router are chosen together, not separately. Google's
terms restrict drawing Google route data on a non-Google map, so the
service refuses `routing.mode: google` alongside an Apple or OpenStreetMap
renderer unless `maps.allow_mixed_vendors` says someone read the terms and
decided. OpenStreetMap routing carries no such restriction, which makes
`osrm` the clean way to have MapKit on iOS.

**Navigation** scores candidate routes against the hourly collision
distribution rather than only distance, so the quickest route and the one that
avoids the junction that crashes at 5pm can be told apart. The provider is an
interface; the straight-line implementation runs with no API key, and Google
Directions drops in behind it when there is one.

**The walkie-talkie is not a microphone.** Six fixed phrases — "after you",
"go ahead", "I'm waiting" and three more — carried 150 m, expiring after 30
seconds. No free-text field anywhere: a client sends a kind and the service
supplies the words. That is the moderation model rather than a simplification.
There is nothing to filter and nothing to report, because the whole vocabulary
was chosen in advance. It exists for the four-way stop where both drivers are
waving each other on and neither moves.

**Real positions.** Both apps had a `Coordinate.mountHope` constant standing
in for GPS, so every driver in Ontario was advised about one junction in
Hamilton. Both now follow the phone, re-asking the service when it has
actually moved, and both say "no location fix" on screen rather than
presenting the default as an answer.

**Auth is built and switched off.** Ed25519 device keys and short-lived HS256
tokens, behind `MAPLELANE_AUTH_MODE`. `off` for development, `required` in
production, and a typo fails closed rather than open. First enrolment is open;
rotating a key requires proving you hold the current one.

**Storage has two modes.** `local` writes to disk inside the backend folder —
the default, nothing to configure and nothing to pay for. `s3` is the same
interface against a bucket. Development costs nothing until there is a reason
for it to cost something.

**Configuration is files, then environment.** `config/config.yaml` plus an
overlay per environment, resolved by Viper in `pkg/config`, with environment
variables overriding both. Changing a deployment is editing YAML and
restarting. Secrets never appear in the files and a test enforces it. The
service refuses to start on a misspelt mode, on `auth.mode=off` in
production, or on a routing vendor with no key — all of which used to be
discovered on the first real request.

## v0.3.0: the backend decides

Until v0.2.0 each app computed everything itself. The scoring model lived in
`RoadScore.swift` *and* `RoadScore.kt`; so did collision severity, the peak
two-hour window, and the rule deciding which Drive advisory wins. Two copies of
every business rule, kept in step by hand.

That was fine while nothing changed, and the weighting is explicitly
provisional — a plausible starting point, not an actuarial model, to be
recalibrated against real Ontario collision data. Recalibrating it meant
editing two codebases, shipping two releases, and waiting for users to update.
Until they did, two drivers could see two different numbers for the same
answers.

So the decisions moved. The apps now render what the service returns and hold
no scoring model of their own.

```
    iOS  ─────┐
              ├────>  backend  ────>  Postgres
    Android ──┘
```

What each side owns:

| The service decides | The apps decide |
|---|---|
| The road score, band and breakdown | How a lane is drawn |
| Whether a history describes a real driver | Map projection and pin placement |
| Collision severity and the peak window | The "420 m away" label |
| Which hotspots are most dangerous, and in what order | Which side of the screen a driver appears on |
| Which Drive advisory wins, and its wording | Colour, type and spacing |

The three domain layers still exist and still import nothing. They became
*vocabulary* rather than *logic*: `RoadScore` carries a value and a band
instead of computing them, and the arithmetic it used to hold — with the tests
that protected it — is in `backend/pkg/domain/score.go`.

### What this bought

- **One weighting.** Recalibration is a deploy, not two app releases.
- **Real collision data becomes possible.** It lands in one service and every
  installed app sees it. This was always the next step that mattered most, and
  it was the hardest thing to do with the figures compiled into two binaries.
- **A stronger privacy guarantee.** See below.
- **Profiles persist.** "Nothing persists" was a listed limitation of v0.2.0.
- **Bands cannot lie.** The seeded fixtures used to store a band next to a
  licence class with nothing keeping them consistent. The service derives the
  band from the stored history, so a driver cannot claim experience they have
  not earned.

### What it cost

- **The apps need a connection to show a score.** Mitigated, not solved: the
  last score the service returned is cached and shown labelled as cached. No
  app recomputes it, because a number an app invented would look identical on
  screen to one the service stands behind.
- **A round trip for a live preview.** `POST /score-preview` scores without
  storing, debounced by 250 ms, so Profile still shows the number moving as you
  answer.
- **Drive mode fails visibly.** With no connection it says "Not connected"
  rather than "Road clear". An app that invents reassurance when it cannot see
  the road is worse than one that admits it cannot see the road.

## Privacy rules

These are not preferences. They are the reason anyone would turn this on.

- **No identity, ever.** No name, no licence number, no plate, no vehicle. The
  app never asks and the schema has no column for any of it, so it cannot leak
  them.
- **Bands out, numbers in.** You see your exact score. Everyone else sees one
  of four words. A number invites ranking; a band invites space.
- **Only while moving.** Position is broadcast while you drive and nowhere
  else. A position is a row with an expiry, not a trail — there is no history
  table, so the service cannot reconstruct where anyone has been.
- **Learners gain, not lose.** Declaring G1 earns more room from everyone
  around you. If the signal ever costs a learner something, the design failed.

The second rule used to be enforced by the type system in each app:
`NearbyDriver` carried a band and no score, and a reflection test failed if
anyone added one. That is a real guarantee, but it only binds *that build of
that app*.

It is now enforced at the wire as well. `NearbyDriverResponse` has no score
field, so the number is never serialised and no client — modified, malicious or
merely out of date — can display what it never received. Tests at three levels
hold it: the struct, the serialised JSON, and the live HTTP response, which is
grepped for the number of a driver who scores 100.

## Status

Version 0.4.0. All three builds compile, run and are tested, and both apps now
read real GPS. Still not usable in a car: every collision figure is an invented
placeholder, and the dash cam and walkie-talkie exist as a service with no
camera or microphone wired to them yet — that work needs a physical phone. The intersections are real Hamilton locations and the hourly
distribution matches the real weekday afternoon peak, but the counts are not
official records — and now every hotspot says so in a field, not just in a
README, so a partial import of real data can retire the disclaimer row by row.

**The next step that matters most is still real Ontario collision data.** What
changed is that it is now a migration rather than a release: decide the source,
the licence and the refresh cadence, write it into `backend/pkg/db/migration`,
and both apps show it the moment the service restarts.

## Tests

352 across three languages, none of which needs a simulator, an emulator, a
device or a database.

```bash
cd backend  && make test                                     # 222
cd ios      && xcodebuild -scheme MapleLaneTests ... test    #  76
cd android  && ./gradlew test                                #  54
```

Three figures are pinned identically in all three, so a drift between a client
and the service fails in whichever suite runs first:

- the worked example — 4 years, G2, no collisions, one claim — scores **62**,
  which is Building
- Mount Hope to Upper James & Rymal is **5696 m**
- that hotspot's worst two-hour window is **16:00–18:00, with 11 collisions**
