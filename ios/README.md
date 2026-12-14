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

Version 0.4.0. The design prototype this was built from is in
[docs/prototype.md](docs/prototype.md).

**This app needs the backend running.** The scoring model, collision history,
nearby drivers and the Drive advisory all live in
[`../backend`](../backend) as of v0.3.0 — the app renders what the service
returns and holds no business rules of its own. Start it first:

```bash
cd ../backend && make migrate && make run
```

---

## Running it

```bash
cd ../backend && make run &       # the app has nothing to show without it
open MapleLane.xcodeproj          # then press Cmd-R
```

From the command line:

```bash
# Build
xcodebuild -project MapleLane.xcodeproj -scheme MapleLane \
  -sdk iphonesimulator -destination 'platform=iOS Simulator,name=iPhone 14' build

# Test
xcodebuild -project MapleLane.xcodeproj -scheme MapleLaneTests \
  -sdk iphonesimulator -destination 'platform=iOS Simulator,name=iPhone 14' test
```

## The four tabs

| Tab | What it does |
|---|---|
| **Profile** | Four questions about your driving. Your road score, the band it falls in, and exactly what builds the number |
| **Map** | Nearby Maple Lane drivers carrying their licence class, collision hotspots sized by severity, and the nearest hotspot's figures |
| **Drive** | Glanceable lane view. Where other drivers are relative to you and one instruction at a time |
| **Insights** | Collision history by location, with a 24-hour histogram and the worst two-hour window |

## The scoring model

A road score runs 0 to 100, higher meaning more experience and a cleaner
record, built from four voluntary answers.

**The weighting is not in this app.** It lives in
[`backend/pkg/domain/score.go`](../backend/pkg/domain/score.go), and the app
fetches it from `GET /api/v1/scoring-model` so that even the band scale on
Profile is drawn from live values rather than constants compiled into the
binary.

That is the point of the v0.3.0 migration. The weighting is explicitly
provisional — a plausible starting point, not an actuarial model, to be
recalibrated against real collision data — and while it lived here it also
lived in `RoadScore.kt`. Recalibrating meant two app releases and waiting for
users to update, during which two drivers could see two different numbers for
the same answers. Now it is one deploy.

What the app does with a score:

- `GET /drivers/{id}` returns it, with the itemised breakdown Profile draws
- `POST /score-preview` scores the form without saving, debounced by 250 ms, so
  the number still moves as you answer
- `DriverCache` replays the last one the service returned when offline, clearly
  labelled as cached

What the app never does is compute one. There is no `RoadScore(history:)`
initialiser any more, and `PrivacyModelTests` asserts that `RoadScore` carries
only an answer and never the inputs to a calculation.

## Privacy rules

These are not preferences. They are the reason anyone would turn this on.

- **No identity, ever.** No name, no licence number, no plate, no vehicle. The
  app never asks, so it cannot leak them.
- **Bands out, numbers in.** You see your exact score. Everyone else sees one
  of four words. A number invites ranking; a band invites space.
- **Only while moving.** Position is broadcast while you drive and nowhere else.
- **Learners gain, not lose.** Declaring G1 earns more room from everyone
  around you. If the signal ever costs a learner something, the design failed.

The second rule is enforced by the type system *and* by the wire. `NearbyDriver`
carries a band and a licence class and **no score**, so there is no way to
render another driver's number anywhere in the app — and since v0.3.0 the
service's `NearbyDriverResponse` has no score field either, so the number never
arrives in the first place. A type rule binds only this build of this app; a
field the server never sends binds every client there will ever be.
`PrivacyModelTests` fails if anyone adds one back to either.

## Toolchain

This project deliberately targets an older toolchain, because it is built on a
2015 MacBook Pro that cannot run anything newer.

| | Version |
|---|---|
| Xcode | 14.2 (build 14C18) |
| Swift | 5.7.2 |
| iOS deployment target | 16.0 |
| iOS SDK | 16.2 |

What that rules out, and what is used instead:

| Not available | Used instead |
|---|---|
| `@Observable` macro (iOS 17) | `ObservableObject` with `@Published` |
| SwiftData (iOS 17) | Actor-backed HTTP clients, `UserDefaults` for the cache |
| `ContentUnavailableView` (iOS 17) | `EmptyStateView`, written by hand |
| iOS 17 `Map` with `MapContentBuilder` | iOS 16 `Map(coordinateRegion:annotationItems:)` |
| Swift macros, Swift 6 concurrency | Plain Swift 5.7 with `async`/`await` and actors |

`async`/`await` and actors **are** available, since those landed in Swift 5.5.

## Regenerating the Xcode project

`MapleLane.xcodeproj` is generated, not hand-maintained. After adding or
removing a Swift file:

```bash
python3 Tools/generate_project.py
```

Normally this job belongs to XcodeGen or Tuist. Neither has a Homebrew bottle
for macOS 12 on Intel, so this script does the same work using only the Python
that ships with macOS. **Never hand-edit the `.xcodeproj`** — the next
regeneration will overwrite it.

## Project layout

```
Sources/
  App/            Composition root, app entry point, tab shell
  Domain/         Entities, value objects, use cases, repository protocols
  Data/
    Remote/       HTTP clients, DTOs, the offline profile cache
    Stub/         Canned responses for previews and tests
  Presentation/   One folder per tab: a View and a ViewModel
  DesignSystem/   Asphalt and maple palette, shared components
  Resources/      Info.plist, asset catalogue
Tests/
  DomainTests/    33 unit tests, no simulator UI and no network required
Tools/
  generate_project.py
```

The one rule that matters: **`Sources/Domain` imports nothing but `Foundation`.**
See [ARCHITECTURE.md](ARCHITECTURE.md).

## Debug helper

Debug builds can open straight onto any tab:

```bash
xcrun simctl launch booted ca.maplelane.app -initialTab drive
```

Valid values: `profile`, `map`, `drive`, `insights`. Compiled out of release builds.

## Current limitations

Deliberate for v0.4.0, not oversights:

- **The backend must be running.** With no service there is no score, because
  the app cannot compute one. Profile shows the last cached score labelled as
  cached; Drive mode says "Not connected" rather than "Road clear", because an
  app that invents reassurance when it cannot see the road is worse than one
  that admits it cannot see the road.
- **All collision figures are invented.** The intersections are real Hamilton
  locations and the hourly shape matches the real weekday afternoon peak, but
  the counts in the seed migration are placeholders. Every hotspot now carries
  `is_placeholder: true`, so the disclaimer is a fact per row rather than a
  blanket assumption.
- **No camera or microphone yet.** The service stores, rolls and pins dash cam
  footage, and carries the walkie-talkie's six phrases, but nothing on this
  side records video or opens a voice channel. That work needs a physical
  phone; a simulator has nothing to film.
- **Google Maps is pinned to SDK 8.3.1.** That is the last release building
  with Xcode 14, which is the last Xcode that runs on macOS 12 — the ceiling
  for a 2015 MacBook Pro. Later releases want Xcode 15, 16 or 26. This pins
  only the *tiles*: routes come from the Routes API, a web service, which
  does not care how old the framework is. Fetch it with
  `Tools/fetch_google_maps.sh`; without it the app builds unchanged and the
  Google renderer says it is not linked.
- **Nearby drivers are seeded, not live.** The service has a `driver_positions`
  table with an expiry, and Drive mode now writes to it, but the five drivers
  around
  you are still fixtures, now held server-side.
- **Cleartext HTTP to localhost.** Fine for a simulator. Not fine the moment
  this leaves one.
- **Simulator only.** Code signing is disabled so the project builds without a
  paid developer account.

Fixed since v0.2.0: **the profile persists.** `DriverCache` writes to
`UserDefaults`, so quitting no longer clears it.
