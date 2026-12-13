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
MapKit, Core Data or URLSession. Everything else is allowed to know about the
Domain; the Domain is not allowed to know about anything else.

This is not architectural purity for its own sake. Three concrete payoffs:

1. **Tests run in milliseconds.** All 16 unit tests execute in 0.04 seconds
   because nothing has to launch a simulator or build a view.
2. **Storage is swappable.** Replacing in-memory storage with a database means
   writing a new type that conforms to an existing protocol. No screen changes.
3. **The map provider is swappable.** The domain's `Coordinate` is a plain
   struct of two doubles. `Sources/Presentation/Map/CoordinateBridge.swift` is
   the *only* file that converts to Apple's `CLLocationCoordinate2D`. Moving to
   Google Maps means rewriting that one bridge file plus the map view.

## The layers

### Domain — `Sources/Domain`

The business, expressed in Swift. No frameworks.

**Value Objects** (`ValueObjects/`) are types that cannot exist in an invalid
state. `ResidentName` is the clearest example:

```swift
let name = try ResidentName("  Aravind  ")   // trimmed to "Aravind"
try ResidentName("")                         // throws .nameIsEmpty
try ResidentName("Aravind2")                 // throws .nameContainsDigits
```

Because the initialiser is the only way to make one, every layer that holds a
`ResidentName` knows it is already valid. No screen re-checks for emptiness.
That is the whole point: validation happens once, at the boundary, in the type.

**Entities** (`Entities/`) have identity that outlives their attributes.
`Resident.renamed(to:)` returns a new value with the *same* `id` and
`joinedAt`, because renaming a person does not create a different person. There
is a test asserting exactly that.

**Repository protocols** (`Repositories/`) are *ports*. The Domain declares
what it needs; it does not say how. `ResidentRepository` has three methods and
no opinion about databases.

**Use Cases** (`UseCases/`) are application behaviour, one job per type.
`SaveResidentNameUseCase` takes raw text, validates it into a `ResidentName`,
decides whether this is a rename or a first save, and persists it. A view model
calls it and does no thinking of its own.

Use cases implement `callAsFunction`, so calling them reads naturally:

```swift
let resident = try await saveResidentName(rawName: "Aravind")
```

### Data — `Sources/Data`

Concrete implementations of the Domain's protocols.

Every repository is an `actor`. Concurrent reads and writes are serialised by
the compiler rather than by a lock someone has to remember to take. This is
also why the repository protocols are `async` — it keeps the door open for a
network or disk implementation later without changing a single call site.

`SampleData` lives here, not in the Domain, because seed content is a detail of
one particular storage implementation.

### Presentation — `Sources/Presentation`

One folder per screen, each with a View and a ViewModel.

ViewModels are `@MainActor final class ... : ObservableObject` with `@Published`
properties. On iOS 17 this would be the `@Observable` macro; Swift 5.7.2 has no
macros, so `ObservableObject` it is.

Screens that load data use `ViewState<Value>`:

```swift
enum ViewState<Value> { case idle, loading, loaded(Value), failed(String) }
```

One enum instead of separate `isLoading` and `errorMessage` properties, so a
screen cannot be loading and failed at the same time. Impossible states stay
impossible.

ViewModels hold **use cases**, never repositories. They never import MapKit or
touch storage.

### App — `Sources/App`

`AppDependencies` is the composition root: the single file that knows which
concrete types exist. Every other file depends on protocols. Switching to a
database is an edit here and nowhere else.

```swift
public var saveResidentName: SaveResidentNameUseCase {
    SaveResidentNameUseCase(repository: residentRepository)
}
```

Views receive it through their initialiser and build their own ViewModel:

```swift
public init(dependencies: AppDependencies) {
    _viewModel = StateObject(wrappedValue: ProfileViewModel(dependencies: dependencies))
}
```

`StateObject(wrappedValue:)` takes an autoclosure, so the ViewModel is created
once for the lifetime of the view, not on every redraw.

`AppDependencies.preview()` returns a container seeded with predictable data,
which is what SwiftUI previews and tests use.

## Where the patterns come from

Researched against the best-regarded open source iOS codebases, adapted to this
toolchain:

| Source | What was taken |
|---|---|
| [kudoleh/iOS-Clean-Architecture-MVVM](https://github.com/kudoleh/iOS-Clean-Architecture-MVVM) | Layer split and the `AppDIContainer` idea. The closest match to this toolchain — it targets Swift 5.7 and iOS 15 |
| [sergdort/ModernCleanArchitectureSwiftUI](https://github.com/sergdort/ModernCleanArchitectureSwiftUI) | DDD layer naming and the rule that Features see only Domain |
| [nalexn/clean-architecture-swiftui](https://github.com/nalexn/clean-architecture-swiftui) | Dependency container injected from the top rather than a global singleton |
| [Dimillian/IceCubesApp](https://github.com/Dimillian/IceCubesApp) | Module decomposition shape — the folder layout mirrors what modules would be. Code is iOS 18 and unusable here |
| [kickstarter/ios-oss](https://github.com/kickstarter/ios-oss) | Testing discipline: every decision lives somewhere that can be unit-tested without UI |
| [pointfreeco/isowords](https://github.com/pointfreeco/isowords) | Dependencies as substitutable values with live and test variants |

The Composable Architecture was considered and rejected. Versions new enough to
be pleasant require Swift macros; the last macro-free release, 0.59.x, has
noticeably worse ergonomics. Plain MVVM over a Clean Architecture core gives
most of the benefit here with none of that friction.

## Testing

`Tests/DomainTests` compiles the Domain and Data sources directly into the test
bundle. There is no `TEST_HOST`, so tests do not launch the app — which is why
all 16 run in 0.04 seconds.

What is covered: value object validation, entity identity across renames, use
case orchestration, sort ordering, and the summary aggregation.

What is not covered yet: ViewModels and views. The ViewModels are written to be
testable — they take dependencies through `init` — so adding those tests means
constructing an `AppDependencies` with in-memory repositories and asserting on
`@Published` values.

## Next steps, in the order worth doing them

1. **Make data survive a restart.** Write `UserDefaultsResidentRepository`
   conforming to `ResidentRepository`, then change one line in
   `AppDependencies`. Nothing else moves. This is the exercise that proves the
   architecture to yourself.
2. **Let reports pick a location.** Either a draggable map pin on the Report
   screen or Core Location for the current position. The `Info.plist` already
   carries the location usage string.
3. **Add ViewModel tests**, starting with `ProfileViewModel`.
4. **Split into local Swift packages.** `Sources/Domain` becomes a package that
   physically cannot import SwiftUI, so the compiler enforces the rule the
   folder structure currently only suggests. This is what every large app in
   the table above eventually does.
5. **Snapshot tests**, following the ios-oss approach, once the screens settle.

## Conventions

- Canadian spelling in user-facing copy: *neighbour*, *colour*.
- Domain errors describe what is wrong; the Presentation layer decides how to
  phrase it for a person.
- Comments explain *why*, not *what*. The code says what it does.
- Anything named `InMemory*` is temporary by design.
