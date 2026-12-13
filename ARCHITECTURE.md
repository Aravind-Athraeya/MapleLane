# Architecture

Maple Lane follows Clean Architecture with a Domain-Driven Design flavour. This
document explains what that means here, why each decision was made, and what to
do when you come back to this in six months.

## The one rule

**Dependencies point inward. The Domain layer depends on nothing.**

```
    Presentation  ──────┐
                        ├──────>  Domain  <──────  Data
    App (composition) ──┘
```

`Sources/Domain` imports only `Foundation`. It has never heard of SwiftUI,
MapKit, Core Data or URLSession. Everything else may know about the Domain; the
Domain may not know about anything else.

Three concrete payoffs:

1. **Tests run in milliseconds.** All 36 unit tests execute in about 0.05
   seconds because nothing launches a simulator or builds a view.
2. **Storage is swappable.** Replacing in-memory storage with a database or a
   live server means writing types that conform to existing protocols.
3. **The map provider is swappable.** `Coordinate` is a plain struct of two
   doubles. `Sources/Presentation/Map/CoordinateBridge.swift` is the *only*
   file that converts to Apple's `CLLocationCoordinate2D`. Moving to Google
   Maps means rewriting that one bridge plus the map view.

## Privacy enforced by the type system

This is the most important design decision in the codebase, so it goes first.

The product rests on one promise: you never learn another driver's exact score.
A comment saying so would be worth nothing. Instead there are two types.

```swift
struct Driver {          // you
    let history: DrivingHistory
    var score: RoadScore { RoadScore(history: history) }
}

struct NearbyDriver {    // everyone else
    let band: ExperienceBand
    let licenceClass: LicenceClass
    // no score. no history. no name.
}
```

`NearbyDriverRepository` returns `NearbyDriver`, never `Driver`. So no
implementation of that port — in-memory today, a server client tomorrow — is
even able to hand back someone else's number. A view cannot render what the
value does not carry.

`PrivacyModelTests` reflects over both types and fails if a `score`, `history`,
`name`, `plate` or `licenceNumber` property ever appears. That is a mistake
which would otherwise sail through review, because it would look like a
harmless convenience.

## The layers

### Domain — `Sources/Domain`

The business, expressed in Swift. No frameworks.

**Value Objects** (`ValueObjects/`) cannot exist in an invalid state.
`DrivingHistory` is the clearest example. It refuses negative counts, refuses
impossible year totals, and refuses a G1 licence held for a decade — because a
G1 expires after five years, so that combination describes nobody. Every layer
holding a `DrivingHistory` knows it is already coherent.

`RoadScore` holds the scoring model. It is the central business rule of the
product, so it lives in one file where it can be changed once and have every
screen, every test and any future server agree.

**Entities** (`Entities/`) have identity that outlives their attributes.
`Driver.updating(history:)` returns a new value with the *same* `id` and
`joinedAt`, because you are the same driver after a birthday.

`DriveSituation` is a read model rather than a stored thing. It exists because
Drive mode is glanced at, not read, so the domain picks the single most
important advisory rather than handing the UI a list and hoping it chooses
well. Its priority rule is tested: a high-severity hotspot within 600 metres
outranks a nearby learner, and band matters more than which car is closest.

**Repository protocols** (`Repositories/`) are *ports*. The Domain declares
what it needs and says nothing about how.

**Use Cases** (`UseCases/`) are application behaviour, one job per type. They
implement `callAsFunction`, so calls read naturally:

```swift
let driver = try await saveDrivingHistory(
    yearsLicensed: 4, licenceClass: .g2,
    atFaultCollisions: 0, insuranceClaims: 1
)
```

### Data — `Sources/Data`

Concrete implementations of the Domain's protocols.

Every repository is an `actor`, so concurrent reads and writes are serialised
by the compiler rather than by a lock someone must remember to take. That is
also why the ports are `async`: it keeps the door open for a network
implementation without changing a single call site.

`SampleCollisionData` lives here, not in the Domain, because seed content is a
detail of one storage implementation. Its hotspot totals are derived from the
hourly buckets so the two can never disagree, and a test enforces that.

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
bundle. There is no `TEST_HOST`, so tests do not launch the app.

36 tests across six files:

| File | What it protects |
|---|---|
| `RoadScoreTests` | The scoring model, band coverage, clamping, breakdown arithmetic |
| `PrivacyModelTests` | That `NearbyDriver` never gains a score or an identity |
| `DrivingHistoryTests` | Validation, including the G1-for-a-decade contradiction |
| `CollisionHotspotTests` | Peak window, severity thresholds, division by zero, seed consistency |
| `DriveSituationTests` | Which advisory wins, and lane grouping |
| `CoordinateTests` | Distance maths and that seed coordinates are actually in Hamilton |

Not covered yet: ViewModels and views. The ViewModels take dependencies through
`init`, so adding those tests means constructing an `AppDependencies` with
in-memory repositories and asserting on `@Published` values.

## Next steps, in the order worth doing them

1. **Real collision data.** `SampleCollisionData` is invented. This is the half
   of the product that works with zero other users, so it is what carries the
   app until a network exists. Decide the Ontario source, the licence, and the
   refresh cadence.
2. **Core Location.** Your position is hard-coded to Mount Hope. The
   `Info.plist` usage string is already there.
3. **Persist the profile.** Write `UserDefaultsDriverRepository` conforming to
   `DriverRepository`, then change one line in `AppDependencies`.
4. **ViewModel tests**, starting with `ProfileViewModel`.
5. **Split into local Swift packages.** `Sources/Domain` becomes a package that
   physically cannot import SwiftUI, so the compiler enforces the rule the
   folder structure currently only suggests.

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
