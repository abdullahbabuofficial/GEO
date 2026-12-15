# GEO Sentinel Agent — iOS

Swift + SwiftUI agent for enrollment, visible live telemetry, and explicit trip recording.

Bundle id (target): `com.geosentinel.agent`

> **macOS + Xcode required to build.** This Linux VM cannot compile or sign an iOS app. Sources and SPM layout are complete for a Mac runner / local Xcode.

## Layout

```
apps/mobile/ios/
├── Package.swift                 # SPM-friendly library target
├── AppHost/                      # Thin @main wrapper for an Xcode Application target
├── GeoSentinelAgent.xcodeproj/   # Stub project shell (open on macOS; flesh out app target)
├── README.md
├── GeoSentinelAgent/
│   ├── App/                      # SwiftUI entry + routing
│   ├── UI/Screens/               # Permissions, Enroll, Tracking (+ trip indicator)
│   ├── Location/                 # Core Location + adaptive sampling
│   ├── Storage/                  # Keychain credentials
│   ├── Network/                  # Enroll HTTP + telemetry WS scaffolds
│   ├── Tracking/                 # Start / pause / stop / record controller
│   ├── Offline/                  # AES-GCM file trip queue
│   └── Resources/
│       ├── Info.plist            # Privacy usage strings + background location mode
│       ├── PrivacyInfo.xcprivacy
│       └── BACKGROUND_LOCATION.md
└── Tests/
```

## Privacy / honesty copy

Screens, banners, and Info.plist usage descriptions state that:

- Tracking is **visible** (system location indicator).
- Sharing is **permission-based** and **revocable**.
- Trip history requires an **explicit** recording action.
- The agent **does not** claim tamper-proof tracking.

## Build (macOS runner)

```bash
cd apps/mobile/ios
# Resolve / typecheck library on macOS:
xcodebuild -scheme GeoSentinelAgent -destination 'generic/platform=iOS' build
# or open in Xcode and create an Application target that depends on the package,
# pointing Info.plist at GeoSentinelAgent/Resources/Info.plist
open Package.swift
```

Simulator:

```bash
xcodebuild -scheme GeoSentinelAgent -destination 'platform=iOS Simulator,name=iPhone 16' test
```

## Contracts (conceptual)

Aligns with repo contracts:

- `POST /api/v1/devices/enroll/confirm`
- `WS /ws/v1/telemetry` (`TelemetryPoint` schema)
- Local pause/stop/record mirrors owner session semantics for device UX

Enrollment confirm falls back to scaffold credentials when the API is unreachable — replace before production.

## Limitations

- Full Xcode application target / signing / provisioning must be completed on macOS.
- `GeoSentinelAgent.xcodeproj` is a stub shell; prefer opening `Package.swift` or generating an app host in Xcode.
- QR camera capture is stubbed (paste token).
- Mock-location detection on iOS is best-effort only (no public mock flag for all sources).
- Telemetry auth header scheme must match final ingest-gateway design.
- Linux agents can only author/review sources — not produce `.ipa` / Simulator builds.
