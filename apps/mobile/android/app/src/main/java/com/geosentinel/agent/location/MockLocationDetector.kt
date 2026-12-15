package com.geosentinel.agent.location

import android.location.Location
import android.os.Build

/**
 * Best-effort mock / developer-location hint. Not a security guarantee —
 * spoofed GNSS and compromised OS images can bypass this flag.
 */
object MockLocationDetector {
    fun isMockSuspected(location: Location): Boolean {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            location.isMock
        } else {
            @Suppress("DEPRECATION")
            location.isFromMockProvider
        }
    }
}
