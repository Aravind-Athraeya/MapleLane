# Maple Lane for Android

Jetpack Compose. Same domain model, same privacy rules and the same backend as
the iOS build in [`../ios`](../ios).

**This app needs the backend running.** As of v0.3.0 the scoring model,
collision history, nearby drivers and the Drive advisory all live in
[`../backend`](../backend); the app renders what the service returns and holds
no business rules of its own.

## Running it

```bash
# The system JDK on this machine is 11.0.1 from 2018 and can no longer
# complete a TLS handshake with Maven Central. Point at a modern one.
export JAVA_HOME="$HOME/.jdks/jdk-17.0.21.1+2/Contents/Home"
export ANDROID_HOME="$HOME/Library/Android/sdk"

cd ../backend && make run &           # the app has nothing to show without it
cd ../android

./gradlew :domain:test :data:test     # 76 unit tests, no emulator needed
./gradlew :app:assembleDebug          # builds app/build/outputs/apk/debug/
./gradlew installDebug                # onto a connected device or emulator
```

The emulator reaches the development machine at **10.0.2.2**, not `localhost` —
inside the emulator, `localhost` is the emulator. That address is a single
constant in `ApiClient.LOCAL_BASE_URL`; on a physical device it has to become
the Mac's LAN address.

Cleartext HTTP is permitted for that one host via
`res/xml/network_security_config.xml` rather than a blanket
`usesCleartextTraffic="true"`. This app broadcasts a driver's position; the day
it talks to a real server it must talk TLS, and the narrowest possible
exemption is what keeps that from being quietly forgotten.

If `JAVA_HOME` is wrong you get a `handshake_failure` while resolving the
Kotlin plugin. That is the symptom of the old JDK, not a network problem.

## Three modules, not one

```
domain/   Entities, value objects, use cases, repository interfaces
data/     HTTP clients, DTOs, stub responses for tests
app/      Compose UI, composition root, the SharedPreferences cache
```

`:domain` is a plain Kotlin library. It has no Android plugin, no Compose, and
nothing from the platform — Gradle will not let it. A check on its imports now
finds only `ca.maplelane` and four functions from `kotlin.math`:

```
$ grep -rh '^import' domain/src/main | grep -v ca.maplelane | sort -u
import kotlin.math.atan2
import kotlin.math.cos
import kotlin.math.sin
import kotlin.math.sqrt
```

Four trigonometry functions, for one haversine. `java.util.UUID` dropped out in
v0.3.0: identity is assigned by the service now, so an id is a `String` that
this module never generates.

This is stricter than the iOS build, where the same rule is enforced by folder
convention and a grep. Here the compiler does it. That split is the step
[`../ios/ARCHITECTURE.md`](../ios/ARCHITECTURE.md) lists as iOS's next move.

The practical payoff: `./gradlew :domain:test :data:test` runs 76 tests in
about a second with no Android SDK, no emulator, no device and no network.
The remaining 36 live in `:app`, because `ProfileState`, `SignInState`,
`SignUpState` and `SessionState` are screen logic worth pinning and they sit
above the module boundary.

`:data` stays a plain Kotlin library too, which is why HTTP goes through
`java.net.HttpURLConnection` rather than OkHttp or Retrofit: five kinds of
request do not justify pulling an Android-flavoured dependency into the one
module that is meant to test on the JVM in milliseconds. The
SharedPreferences-backed cache lives in `:app` for the same reason — it needs
`android.content.Context`, so it implements an interface `:data` declares. The
`EncryptedSharedPreferences` token store added in v0.4.0 follows the same
pattern: `TokenStore` is declared in `:data` and `EncryptedTokenStore`
implements it in `:app`.

## Tests

| File | Module | What it protects |
|---|---|---|
| `PrivacyModelTest` | domain | That `NearbyDriver` never gains a score or an identity, and that `RoadScore` never gains the inputs to a calculation |
| `DrivingHistoryTest` | domain | Local validation, including the G1-for-a-decade contradiction |
| `CoordinateTest` | domain | Distance maths |
| `ApiContractTest` | data | That the service's responses decode into the right domain values |
| `CredentialsTest` | domain | That an awkward but legal email address is accepted and an obvious mistake is not, and that twelve characters means twelve |
| `AuthUseCaseTest` | domain | That a credential the app can already tell is wrong never becomes a request |
| `AuthSessionTest` | data | The session machinery against a real JDK HTTP server: the bearer header, one refresh per 401, and that two concurrent 401s cause exactly **one** refresh |
| `SignInStateTest` / `SignUpStateTest` | app | That the service's own wording is what a person is shown, and that submit is dead while a request is out |
| `SessionStateTest` | app | That `MAPLELANE_AUTH_MODE=off` still reaches the app without a sign-in |

112 tests, up from 47 in v0.3.0. `DriveSessionTest` covers the drive pseudonym
and `ProfileStateTest` covers what the Profile screen shows, mirroring the iOS
suite case for case. The 65 added in v0.4.0 are all accounts.

The one worth reading is `two concurrent 401s cause exactly one refresh`. The
contract rotates the refresh token on every use, so a second simultaneous
refresh presents a token the service revoked microseconds earlier and signs a
working session out. It is tested against a real `com.sun.net.httpserver`
instance — which ships with the JDK and so costs no dependency — because a
simulated race is not a race.

`RoadScoreTest`, `CollisionHotspotTest`,
`DriveSituationTest`, `SeedDataTest` and `UseCaseTest` moved to
`backend/pkg/domain` and `backend/pkg/db` along with the logic and the seed
data they protected — they assert the same worked examples there, in Go.

What replaced them is `ApiContractTest`, which protects what is now actually at
risk: that a response the service sends decodes correctly, that an unknown band
degrades to the most cautious one rather than the most flattering, and that an
unknown advisory kind does **not** quietly become "clear" — a future
server-side warning turning into silence on an older app is the most dangerous
failure mode this API has.

Three figures are pinned identically here, in Swift and in Go, so a drift
between a client and the service fails in whichever suite runs first: the
worked example scores **62**, Mount Hope to Upper James & Rymal is **5696 m**,
and that hotspot peaks **16:00–18:00 with 11 collisions**.

## Differences from iOS

| | iOS | Android |
|---|---|---|
| Module boundary | Folders plus a grep | Gradle modules, compiler-enforced |
| Concurrency | `actor` | `Mutex` behind `suspend` functions |
| Observability | `ObservableObject` | Compose `mutableStateOf` |
| Map | MapKit | A Canvas schematic |
| HTTP | `URLSession` | `HttpURLConnection` |
| JSON | `Codable` | kotlinx.serialization |
| Offline cache | `UserDefaults` | `SharedPreferences` |
| Refresh token | Keychain | `EncryptedSharedPreferences` |
| Service address | `localhost` | `10.0.2.2` |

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
| kotlinx.serialization | 1.5.1 | Last line that pairs with Kotlin 1.8.22; its plugin must also match exactly |
| security-crypto | 1.1.0-alpha06 | The newest release AGP 7.4.2 accepts; alpha07 and 1.1.0 both demand AGP 8.1.1 and compileSdk 34 |
| compileSdk | 33 | Compose needs 33 or newer |
| minSdk | 24 | |

## Current limitations

Same as iOS, and for the same reasons:

- **The backend must be running.** With no service there is no score, because
  the app cannot compute one. Profile shows the last cached score labelled as
  cached; Drive mode says "Not connected" rather than "Road clear".
- **All collision figures are invented.** Real Hamilton intersections, real
  weekday-afternoon shape, placeholder counts. Every hotspot now carries
  `isPlaceholder`, so it is a fact per row rather than a blanket assumption.
- **No camera or microphone yet.** The service stores, rolls and pins dash cam
  footage and carries the walkie-talkie's six phrases, but nothing here records
  video or opens a voice channel. That needs a physical phone.
- **No Google Maps.** The schematic Canvas map is still the map. Routes are
  scored by the service; drawing them on Google tiles needs a billable key.
- **Nearby drivers are seeded**, not live. The service has a `driver_positions`
  table with an expiry, and Drive mode writes to it, but the five drivers
  around you are still seed rows.
- **Cleartext HTTP to 10.0.2.2.** Scoped to that host, but still cleartext.
- **No email verification and no password reset.** Both are named in
  `backend/docs/AUTH_CONTRACT.md` as out of scope, and both are said out loud on
  the sign-up screen rather than discovered: nothing proves an address belongs to
  the person who typed it, and a forgotten password is an unrecoverable account.
- **`accounts_required` is not published yet.** The gate is a flag read from
  `/client-config`, defaulting to false, so every deployment today behaves as
  `MAPLELANE_AUTH_MODE=off` and an unauthenticated driver goes straight to the
  map with accounts offered rather than demanded. Until the service publishes the
  field, the required path is exercised only by `SessionStateTest`.
- **No instrumented tests.** The 112 here are JVM tests. UI tests would need an
  emulator, and this machine is a 2015 Intel MacBook.

Fixed since v0.2.0: **the profile persists.** `SharedPreferencesDriverCache`
means closing the app no longer clears it.
