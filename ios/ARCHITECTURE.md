# Architecture

Maple Lane follows Clean Architecture with a Domain-Driven Design flavour. This
document explains what that means here, why each decision was made, and what to
do when you come back to this in six months.

## The one rule

**Dependencies point inward. The Domain layer depends on nothing.**

```
    Presentation  ──────┐
                        ├──────>  Domain  <──────  Data  ────>  backend
    App (composition) ──┘                                        (Go service)
```

`Sources/Domain` imports only `Foundation`. It has never heard of SwiftUI,
MapKit, Core Data or URLSession. Everything else may know about the Domain; the
Domain may not know about anything else.

Three concrete payoffs:

1. **Tests run in milliseconds.** All 33 unit tests execute in about 0.08
   seconds because nothing launches a simulator, builds a view, or opens a
   socket.
2. **Storage is swappable.** Replacing in-memory storage with a database or a
   live server means writing types that conform to existing protocols. This
   was tested in v0.3.0 and broadly held: see "What v0.3.0 changed" below.
3. **The map provider is swappable.** `Coordinate` is a plain struct of two
   doubles. `Sources/Presentation/Map/CoordinateBridge.swift` is the *only*
   file that converts to Apple's `CLLocationCoordinate2D`. Moving to Google
   Maps means rewriting that one bridge plus the map view.

## What v0.3.0 changed

Until v0.2.0 the Domain held the business rules *and* computed them. The
scoring model lived in `RoadScore.swift` and, identically, in `RoadScore.kt` on
Android — two copies of one provisional weighting, kept in step by hand.

In v0.3.0 the **decisions** moved to the Go service in [`../backend`](../backend).
The layering did not change; what each layer contains did.

| | v0.2.0 | v0.3.0 |
|---|---|---|
| `RoadScore` | Computed the score from a history | Carries the score the service computed |
| `CollisionHotspot` | Derived severity and peak window | Carries both |
| `DriveSituation` | Applied the advisory priority rule | Carries the chosen advisory |
| `DrivingHistory` | Validated authoritatively | Validates locally for instant form feedback; the service decides |
| `Data/` | `InMemory*` repositories over `Sample*` seed | HTTP clients over the same ports |

The Domain types became **vocabulary** rather than **logic**. `ExperienceBand`
still has four cases, because a view switches on them to pick a colour, but
which band a score falls into is no longer decided here.

The prediction in this document held up in the part it was about:
`AppDependencies` is where the concrete types changed, and the use cases and
view models above it kept their shapes. What it did not anticipate is that
moving a *decision* is a bigger change than moving *storage* — the value types
themselves had to stop computing, which the old tests were built around.

Those tests moved with the logic. `RoadScoreTests`, `CollisionHotspotTests` and
`DriveSituationTests` are now `backend/pkg/domain/*_test.go`, asserting the same
worked examples. What replaced them here is `APIContractTests`, which protects
the thing that is now actually at risk: that a response the service sends
decodes into the right domain values.

## Privacy enforced by the type system, and now by the wire

This is the most important design decision in the codebase, so it goes first.

The product rests on one promise: you never learn another driver's exact score.
A comment saying so would be worth nothing. Instead there are two types.

```swift
struct Driver {          // you
    let history: DrivingHistory
    let score: RoadScore      // computed by the service, carried here
}

struct NearbyDriver {    // everyone else
    let band: ExperienceBand
    let licenceClass: LicenceClass
    // no score. no history. no name.
}
```

`NearbyDriverRepository` returns `NearbyDriver`, never `Driver`. So no
implementation of that port is even able to hand back someone else's number. A
view cannot render what the value does not carry.

`PrivacyModelTests` reflects over both types and fails if a `score`, `history`,
`name`, `plate` or `licenceNumber` property ever appears. That is a mistake
which would otherwise sail through review, because it would look like a
harmless convenience.

**v0.3.0 made this stronger.** A type-system rule binds only this build of this
app; a modified client could have rendered any field the server chose to send.
The service's `NearbyDriverResponse` has no score field, so the number is never
serialised at all. `PrivacyModelTests` now also asserts that `NearbyDriverDTO`
has nowhere to put one, and that a score arriving in a payload anyway does not
survive decoding — the test that would catch a *server* mistake rather than a
client one.

## The layers

### Domain — `Sources/Domain`

The business, expressed in Swift. No frameworks.

**Value Objects** (`ValueObjects/`) cannot exist in an invalid state.
`DrivingHistory` is the clearest example. It refuses negative counts, refuses
impossible year totals, and refuses a G1 licence held for a decade — because a
G1 expires after five years, so that combination describes nobody. Every layer
holding a `DrivingHistory` knows it is already coherent.

`RoadScore` used to hold the scoring model, on the reasoning that the central
business rule should live in one file where it can be changed once and have
every screen, every test and any future server agree. That reasoning was right
and the location was wrong: "one file" meant one file *per platform*. The model
is now in `backend/pkg/domain/score.go` and `RoadScore` carries its answer.

**Entities** (`Entities/`) have identity that outlives their attributes.
`Driver.updating(history:)` returns a new value with the *same* `id` and
`joinedAt`, because you are the same driver after a birthday.

`DriveSituation` is a read model rather than a stored thing. It exists because
Drive mode is glanced at, not read, so one party picks the single most
important advisory rather than handing the UI a list and hoping it chooses
well. Since v0.3.0 that party is the service, and the priority rule it applies
— a high-severity hotspot within 600 metres outranks a nearby learner, and band
matters more than which car is closest — is tested in
`backend/pkg/domain/situation_test.go`. `DriveSituation` carries the answer and
the lane grouping that goes with it.

**Repository protocols** (`Repositories/`) are *ports*. The Domain declares
what it needs and says nothing about how.

**Use Cases** (`UseCases/`) are application behaviour, one job per type. They
implement `callAsFunction`, so calls read naturally. Several got *thinner* in
v0.3.0: `LoadDriveSituationUseCase` used to fan out to two repositories and
apply the priority rule, and is now a single call.

```swift
let driver = try await saveDrivingHistory(
    yearsLicensed: 4, licenceClass: .g2,
    atFaultCollisions: 0, insuranceClaims: 1
)
```

### Data — `Sources/Data`

Concrete implementations of the Domain's protocols.

- `Remote/` — the HTTP clients. `APIClient` is the only file in the app that
  knows a network exists; `APIModels` holds the DTOs and their mapping onto
  Domain types. The DTOs are deliberately separate rather than making the
  Domain `Codable`: the Domain should not know a wire format exists.
- `Remote/DriverCache` — the last profile the service returned, in
  `UserDefaults`. The app has no scoring model, so without this a bad
  connection would mean an empty Profile tab. It replays the service's answer
  verbatim and never recomputes it; a test asserts that by storing a score that
  no published weighting would produce and checking it comes back unchanged.
- `Stub/` — canned responses for previews and tests.

Every repository is an `actor`, so concurrent reads and writes are serialised
by the compiler rather than by a lock someone must remember to take. That is
also why the ports were `async` from the start: it kept the door open for a
network implementation without changing a single call site, and in v0.3.0 that
is exactly what happened.

`SampleCollisionData` is gone. The seed lives in
`backend/pkg/db/migration`, where the hotspot totals are derived from the
hourly buckets in SQL so the two still cannot disagree — the Swift version did
this with a private helper; the database does it now.

The `Stub/` repositories are **not** a second implementation of the business
rules. They return hardcoded responses that the real service computed once. The
distinction matters: the old `InMemory*` repositories held seed data and let the
Domain compute over it, which is exactly the duplication this migration
removed. A stub that computes nothing cannot drift from the service, because it
has no opinion to drift with.

### Presentation — `Sources/Presentation`

One folder per tab, each with a View and a ViewModel.

ViewModels are `@MainActor final class ... : ObservableObject` with `@Published`
properties. On iOS 17 this would be the `@Observable` macro; Swift 5.7.2 has no
macros.

Screens that load data use `ViewState<Value>`:

```swift
enum ViewState<Value> { case idle, loading, loaded(Value), failed(String) }
```

One enum instead of separate `isLoading` and `errorMessage` properties, so a
screen cannot be loading and failed at the same time.

ViewModels hold **use cases**, never repositories, and never import MapKit.

### App — `Sources/App`

`AppDependencies` is the composition root: the single file that names concrete
types. Switching to a database or a live server is an edit here and nowhere else.

Views receive it and build their own ViewModel:

```swift
public init(dependencies: AppDependencies) {
    _viewModel = StateObject(wrappedValue: ProfileViewModel(dependencies: dependencies))
}
```

`StateObject(wrappedValue:)` takes an autoclosure, so the ViewModel is created
once for the view's lifetime, not on every redraw.

## Where the patterns come from

Researched against the best-regarded open source iOS codebases, adapted to this
toolchain:

| Source | What was taken |
|---|---|
| [kudoleh/iOS-Clean-Architecture-MVVM](https://github.com/kudoleh/iOS-Clean-Architecture-MVVM) | Layer split and the `AppDIContainer` idea. The closest match to this toolchain — it targets Swift 5.7 and iOS 15 |
| [sergdort/ModernCleanArchitectureSwiftUI](https://github.com/sergdort/ModernCleanArchitectureSwiftUI) | DDD layer naming and the rule that features see only the Domain |
| [nalexn/clean-architecture-swiftui](https://github.com/nalexn/clean-architecture-swiftui) | Dependency container injected from the top rather than a global singleton |
| [Dimillian/IceCubesApp](https://github.com/Dimillian/IceCubesApp) | Module decomposition shape. Code is iOS 18 and unusable here |
| [kickstarter/ios-oss](https://github.com/kickstarter/ios-oss) | Testing discipline: every decision lives somewhere unit-testable without UI |
| [pointfreeco/isowords](https://github.com/pointfreeco/isowords) | Dependencies as substitutable values with live and test variants |

The Composable Architecture was considered and rejected. Versions new enough to
be pleasant need Swift macros; the last macro-free release, 0.59.x, has
noticeably worse ergonomics.

## Testing

`Tests/DomainTests` compiles the Domain and Data sources directly into the test
bundle. There is no `TEST_HOST`, so tests do not launch the app. Note that
`Sources/App` is **not** in the test bundle, which is why
`AppDependencies.preview()` lives in `App/` and the stubs it uses live in
`Data/Stub/`.

64 tests across eight files:

| File | What it protects |
|---|---|
| `APIContractTests` | That the service's responses decode into the right Domain values |
| `PrivacyModelTests` | That neither `NearbyDriver` nor its DTO ever gains a score or an identity |
| `DriverCacheTests` | That a cached score round-trips and is replayed, never recomputed |
| `DrivingHistoryTests` | Local validation, including the G1-for-a-decade contradiction |
| `CoordinateTests` | Distance maths, pinned against the figure the service computes |
| `ProfileViewModelTests` | What the Profile screen shows, and that it never invents a score |
| `DriveSessionTests` | That the pseudonym does not outlive the drive |
| `LocationTests` | That the screens follow the phone, and say so when they cannot |

The scoring, severity and advisory tests moved to
`backend/pkg/domain`, with the logic they protect. Three figures are pinned
identically on both sides so a drift fails in whichever suite runs first: the
worked example scores **62**, Mount Hope to Upper James & Rymal is **6598 m**,
and that hotspot peaks **16:00–18:00 with 11 collisions**.

The ViewModel tests this file listed as a next step from v0.2.0 exist as of
v0.4.0. They were a two-line setup once the `Stub/` repositories were there,
which is the argument for having built those rather than letting previews
reach for the live service.

Not covered yet: the views themselves.

## Next steps, in the order worth doing them

1. **Real collision data.** Still the most important thing, and now a migration
   rather than a release: write it into `backend/pkg/db/migration` and both
   apps see it on restart. Decide the Ontario source, the licence, and the
   refresh cadence.
2. **Camera capture for the dash cam.** The service already segments, rolls,
   pins and deletes; what is missing is the half that records. Needs a
   physical phone, and needs the client-side encryption written first — the
   service is meant to hold footage it cannot read.
3. **A voice channel for the walkie-talkie.** The six phrases work today and
   are deliberately not a microphone. Live voice, if it happens, goes phone to
   phone between two drivers who both accepted it, not through the service.
4. **Google Maps.** Both the Directions provider and the map tiles are behind
   an interface already; both need a billable key.
5. **Split into local Swift packages.** `Sources/Domain` becomes a package that
   physically cannot import SwiftUI, so the compiler enforces the rule the
   folder structure currently only suggests. Android already has this via
   Gradle modules.
6. **TLS and authentication.** The service is wide open and speaks cleartext
   HTTP on localhost. Fine for a simulator; not fine the moment it leaves one.

Persisting the profile, item 3 on the old list, is done — `DriverCache` writes
to `UserDefaults`, so a profile now survives a relaunch.

## Open questions the code cannot answer

- **The cold start.** One driver on the road sees nobody. Insights has to carry
  the app until the network exists, which argues for making it the lead feature.
- **Honest answers.** Nothing stops a driver claiming a clean record. Insurer
  verification would fix it and would break the no-identity rule. Probably a
  self-declared versus verified badge.
- **The screen itself.** An app that makes people look down while driving is a
  net harm. Drive mode may have to be audio-first, or CarPlay only.

## Conventions

- Canadian spelling in user-facing copy: *licence* as a noun, *neighbour*, *colour*.
- Domain errors describe what is wrong; the Presentation layer phrases it.
- Comments explain *why*, not *what*.
- Anything named `InMemory*` or `Sample*` is temporary by design.
