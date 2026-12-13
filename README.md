# Maple Lane

A neighbourhood watch app for Mount Hope, Hamilton. Neighbours see safety
alerts, view reported incidents on a map, and report what they have seen.
There are no accounts: you type a first name, press Save, and that name is
attached to anything you report.

This is version 0.1.0 — a working skeleton with a real architecture, built to
grow rather than to be thrown away.

---

## Running it

```bash
open MapleLane.xcodeproj          # then press Cmd-R
```

Or from the command line:

```bash
# Build
xcodebuild -project MapleLane.xcodeproj -scheme MapleLane \
  -sdk iphonesimulator -destination 'platform=iOS Simulator,name=iPhone 14' build

# Test
xcodebuild -project MapleLane.xcodeproj -scheme MapleLaneTests \
  -sdk iphonesimulator -destination 'platform=iOS Simulator,name=iPhone 14' test
```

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
for macOS 12 on Intel, so `Tools/generate_project.py` does the same work using
only the Python that ships with macOS. **Never hand-edit the `.xcodeproj`** —
the next regeneration will overwrite it.

## Project layout

```
Sources/
  App/            Composition root, app entry point, tab shell
  Domain/         Entities, value objects, use cases, repository protocols
  Data/           In-memory repository implementations, seed data
  Presentation/   One folder per screen: a View and a ViewModel
  DesignSystem/   Colours, spacing, shared view modifiers
  Resources/      Info.plist, asset catalogue
Tests/
  DomainTests/    Unit tests, no simulator UI required
Tools/
  generate_project.py
```

The one rule that matters: **`Sources/Domain` imports nothing but `Foundation`.**
No SwiftUI, no MapKit, no UIKit. If you ever need to add one of those imports
to a domain file, the logic belongs in a different layer. See
[ARCHITECTURE.md](ARCHITECTURE.md).

## The five tabs

| Tab | What it does |
|---|---|
| **Home** | Greeting, urgent alert count, reports this week, latest alert, recent reports |
| **Map** | Incidents plotted on Mount Hope, colour-coded by type, filterable, tap a pin for detail |
| **Report** | Submit an incident: type, description, and whether to attach your name |
| **Alerts** | All safety alerts, sorted urgent first, filterable by severity |
| **Profile** | Enter a first name and save it. No account, no password |

## Debug helper

Debug builds can open straight onto any tab, which is how the screenshots and
UI checks are produced:

```bash
xcrun simctl launch booted ca.maplelane.app -initialTab map
```

Valid values: `home`, `map`, `report`, `alerts`, `profile`. The flag is
compiled out of release builds.

## Current limitations

These are deliberate for v0.1.0, not oversights:

- **Nothing persists.** Quitting the app clears the saved name and any reports.
  Swapping `InMemoryResidentRepository` for a Core Data or file-backed version
  is a one-file change; see ARCHITECTURE.md.
- **Reports all land at the same coordinate.** The Report screen does not yet
  let you pick a location or use GPS.
- **No real alert feed.** Alerts come from `SampleData`.
- **Simulator only.** Code signing is disabled so the project builds without a
  paid developer account. To run on a real iPhone you will need to set a team
  and re-enable signing in `Tools/generate_project.py`.
- **No app icon.** The asset catalogue has an empty `AppIcon` slot.
