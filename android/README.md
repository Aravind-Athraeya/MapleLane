# Maple Lane for Android

Jetpack Compose. Same domain model, same scoring, same privacy rules as the
iOS build in [`../ios`](../ios).

## Running it

```bash
# The system JDK on this machine is 11.0.1 from 2018 and can no longer
# complete a TLS handshake with Maven Central. Point at a modern one.
export JAVA_HOME="$HOME/.jdks/jdk-17.0.21.1+2/Contents/Home"
export ANDROID_HOME="$HOME/Library/Android/sdk"

./gradlew :domain:test :data:test     # 45 unit tests, no emulator needed
./gradlew :app:assembleDebug          # builds app/build/outputs/apk/debug/
./gradlew installDebug                # onto a connected device or emulator
```

If `JAVA_HOME` is wrong you get a `handshake_failure` while resolving the
Kotlin plugin. That is the symptom of the old JDK, not a network problem.

## Three modules, not one

```
domain/   Entities, value objects, use cases, repository interfaces
data/     In-memory repositories, seed collision data
app/      Compose UI, composition root
```

`:domain` is a plain Kotlin library. It has no Android plugin, no Compose, and
nothing from the platform — Gradle will not let it. A check on its imports finds
only `ca.maplelane`, `java.util` and `kotlin.math`.

This is stricter than the iOS build, where the same rule is enforced by folder
convention and a grep. Here the compiler does it. That split is the step
[`../ios/ARCHITECTURE.md`](../ios/ARCHITECTURE.md) lists as iOS's next move.

The practical payoff: `./gradlew :domain:test` runs 45 tests in about a second
with no Android SDK, no emulator, and no device.

## Tests

| File | Module | What it protects |
|---|---|---|
| `RoadScoreTest` | domain | The scoring model, band coverage, clamping, breakdown arithmetic |
| `PrivacyModelTest` | domain | That `NearbyDriver` never gains a score or an identity |
| `DrivingHistoryTest` | domain | Validation, including the G1-for-a-decade contradiction |
| `CollisionHotspotTest` | domain | Peak window, severity thresholds, division by zero |
| `DriveSituationTest` | domain | Which advisory wins, and lane grouping |
| `CoordinateTest` | domain | Distance maths |
| `SeedDataTest` | data | Seed totals match their hourly buckets, coordinates are in Hamilton, pins are not stacked |
| `UseCaseTest` | data | Use cases against the real in-memory repositories, no mocks |

45 tests. The iOS build has 36; the extra nine are the use case and seed tests,
which live here because this split puts the implementations in their own module.

## Differences from iOS

| | iOS | Android |
|---|---|---|
| Module boundary | Folders plus a grep | Gradle modules, compiler-enforced |
| Concurrency | `actor` | `Mutex` behind `suspend` functions |
| Observability | `ObservableObject` | Compose `mutableStateOf` |
| Map | MapKit | A Canvas schematic |

**The map is the one real gap.** Google's Maps SDK needs a billable API key, so
the map screen draws its own schematic: your position at the centre, nearby
drivers and hotspots projected around you on a flat projection. It works
offline and costs nothing.

It also demonstrates the architecture's claim. `Coordinate` is two plain
doubles, so the map provider is a presentation detail. Dropping in Google Maps
or Mapbox means replacing `RoadMapScreen.kt` and nothing beneath it.

## Toolchain

| | Version | Why |
|---|---|---|
| JDK | 17 (Temurin) | 11.0.1 cannot reach Maven Central over TLS |
| Gradle | 7.6.4 | |
| AGP | 7.4.2 | AGP 8 needs more setup than this buys |
| Kotlin | 1.8.22 | |
| Compose Compiler | 1.4.8 | Must match Kotlin 1.8.22 exactly |
| compileSdk | 33 | Compose needs 33 or newer |
| minSdk | 24 | |

## Current limitations

Same as iOS, and for the same reasons:

- **All collision figures are invented.** Real Hamilton intersections, real
  weekday-afternoon shape, placeholder counts. Every screen showing one says so.
- **No GPS.** Position is hard-coded to Mount Hope.
- **Nearby drivers are seeded**, not live. There is no server.
- **Nothing persists.** Closing the app clears your profile.
- **No instrumented tests.** The 45 here are JVM tests. UI tests would need an
  emulator, and this machine is a 2015 Intel MacBook.
