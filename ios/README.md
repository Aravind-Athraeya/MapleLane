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

Version 0.2.0. The design prototype this was built from is in
[docs/prototype.md](docs/prototype.md).

---

## Running it

```bash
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
record. It is built from four voluntary answers:

| Input | Contribution |
|---|---|
| Years licensed | 6 points each, capped at 10 years, so 60 maximum |
| Licence class | G1 adds 0, G2 adds 12, G adds 24 |
| At-fault collisions | 30 if none, otherwise 30 minus 18 per collision, floored at 0 |
| Insurance claims | 4 points off each |

Four bands sit on that scale: **Learning** 0 to 39, **Building** 40 to 64,
**Established** 65 to 84, **Seasoned** 85 to 100.

This weighting is provisional. It is a plausible starting point, not an
actuarial model, and it should be recalibrated against real collision data.
It lives in one file, `Sources/Domain/ValueObjects/RoadScore.swift`.

## Privacy rules

These are not preferences. They are the reason anyone would turn this on.

- **No identity, ever.** No name, no licence number, no plate, no vehicle. The
  app never asks, so it cannot leak them.
- **Bands out, numbers in.** You see your exact score. Everyone else sees one
  of four words. A number invites ranking; a band invites space.
- **Only while moving.** Position is broadcast while you drive and nowhere else.
- **Learners gain, not lose.** Declaring G1 earns more room from everyone
  around you. If the signal ever costs a learner something, the design failed.

The second rule is enforced by the type system, not by convention.
`NearbyDriver` carries a band and a licence class and **no score**, so there is
no way to render another driver's number anywhere in the app. `PrivacyModelTests`
fails if anyone adds one back.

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
| SwiftData (iOS 17) | Actor-backed in-memory repositories |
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
  Data/           In-memory repositories, seed collision data
  Presentation/   One folder per tab: a View and a ViewModel
  DesignSystem/   Asphalt and maple palette, shared components
  Resources/      Info.plist, asset catalogue
Tests/
  DomainTests/    36 unit tests, no simulator UI required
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

Deliberate for v0.2.0, not oversights:

- **All collision figures are invented.** The intersections are real Hamilton
  locations and the hourly shape matches the real weekday afternoon peak, but
  the counts in `SampleCollisionData` are placeholders. Every screen showing
  them says so.
- **No GPS.** Your position is hard-coded to Mount Hope. Core Location is not
  wired up, though the `Info.plist` already carries the usage string.
- **Nearby drivers are seeded, not live.** There is no server, so the five
  drivers around you are fixtures.
- **Nothing persists.** Quitting clears your profile.
- **Simulator only.** Code signing is disabled so the project builds without a
  paid developer account.
- **No app icon.** Three directions are sketched in the design prototype; none
  is drawn yet.
