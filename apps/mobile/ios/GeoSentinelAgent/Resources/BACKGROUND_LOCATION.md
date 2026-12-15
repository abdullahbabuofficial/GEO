# Background location notes (iOS)

## Policy

GEO Sentinel Agent never tracks silently.

1. User must enroll this device.
2. User must grant Location permission.
3. User must explicitly **Start live** (and optionally **Start recording**).
4. While updates run, iOS shows the system blue location indicator / Dynamic Island pill.
5. User can **Pause**, **Stop**, or revoke permission / clear enrollment anytime.

## Capability wiring

| Setting | Value | Why |
|---|---|---|
| `UIBackgroundModes` → `location` | Present in `Info.plist` | Allows updates after leaving the app **only when Always authorized** |
| `allowsBackgroundLocationUpdates` | Set `true` only while tracking and Always granted | Avoids idle background drain |
| `showsBackgroundLocationIndicator` | `true` | Keeps sharing visible |
| `NSLocationWhenInUseUsageDescription` | Honest copy | First prompt |
| `NSLocationAlwaysAndWhenInUseUsageDescription` | Honest copy | Second, explicit Always step |

## Authorization flow

1. Request **When In Use** before the first Start.
2. Only after When In Use is granted, optionally request **Always** with clear UI copy.
3. If denied/restricted, surface in-app guidance to Settings — do not retry in a loop.

## What we do not claim

- Tamper-proof location
- Detection of all spoofing / jailbreak / mock GNSS
- Silent always-on surveillance

Live points remain volatile server-side (≤ 90s TTL). Durable history requires explicit trip recording.
