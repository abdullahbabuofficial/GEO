# GEO Sentinel Agent — Android

Kotlin + Jetpack Compose agent for enrollment, visible live telemetry, and explicit trip recording.

Application id: `com.geosentinel.agent`

## What this scaffold includes

| Area | Location |
|---|---|
| Enroll (token / QR payload paste) | `ui/screens/EnrollScreen.kt` |
| Permissions education | `ui/screens/PermissionsEducationScreen.kt` |
| Tracking start / pause / stop | `ui/screens/TrackingScreen.kt` + `tracking/TrackingController.kt` |
| Trip recording indicator | `TrackingScreen` |
| Fused Location + adaptive sampling | `location/` |
| Mock-location flag | `location/MockLocationDetector.kt` |
| EncryptedSharedPreferences credentials | `storage/SecureCredentialStore.kt` |
| Foreground service + visible notification | `service/TrackingForegroundService.kt` |
| Offline encrypted trip queue (Room + EncryptedFile stub) | `offline/` |
| Telemetry WS + enroll HTTP scaffolds | `network/` |

## Privacy / honesty copy

UI and notification text state that:

- Tracking is **visible** (persistent notification while sharing).
- Sharing is **permission-based** and **revocable**.
- Trip history requires an **explicit** recording action.
- The agent **does not** claim tamper-proof tracking.

## Requirements

- Android Studio Ladybug+ or JDK 17 + Android SDK 35
- Device/emulator with Google Play services (Fused Location)
- Network reachability to GEO Sentinel `core-api` and `ingest-gateway`

## Build

```bash
cd apps/mobile/android
# Once: generate wrapper if missing
# gradle wrapper --gradle-version 8.9

./gradlew :app:assembleDebug
```

Install:

```bash
./gradlew :app:installDebug
```

Configure ingest/API bases in `app/build.gradle.kts` (`INGEST_WS_BASE`, `API_BASE`) or via product flavors later.

## Contracts (conceptual)

Aligns with repo contracts:

- `POST /api/v1/devices/enroll/confirm`
- `WS /ws/v1/telemetry` (`TelemetryPoint` schema)
- Owner-driven session pause/stop semantics mirrored locally for device UX

Enrollment confirm currently falls back to local scaffold credentials when the API is unreachable — replace before production.

## Limitations

- Full Gradle wrapper jar is not vendored here; use Android Studio sync or `gradle wrapper`.
- CameraX QR scanner is stubbed (paste token).
- Background location “Allow all the time” is a separate Android 10+ system dialog not auto-chained.
- Telemetry auth header scheme must match final ingest-gateway design.
- Linux CI without Android SDK cannot fully compile/sign APKs unless the SDK is installed.
