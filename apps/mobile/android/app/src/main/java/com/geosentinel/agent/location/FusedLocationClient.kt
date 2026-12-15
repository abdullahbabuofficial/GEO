package com.geosentinel.agent.location

import android.annotation.SuppressLint
import android.content.Context
import android.os.Looper
import com.google.android.gms.location.LocationCallback
import com.google.android.gms.location.LocationRequest
import com.google.android.gms.location.LocationResult
import com.google.android.gms.location.LocationServices
import com.google.android.gms.location.Priority
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow

/**
 * Fused Location Provider wrapper with adaptive sampling hooks and mock flag.
 */
class FusedLocationClient(
    context: Context,
    private val samplingPolicy: AdaptiveSamplingPolicy = DefaultAdaptiveSampling,
) {
    private val client = LocationServices.getFusedLocationProviderClient(context)

    @SuppressLint("MissingPermission")
    fun observe(
        samplingContext: SamplingContext,
    ): Flow<AgentLocation> = callbackFlow {
        val request = LocationRequest.Builder(
            Priority.PRIORITY_HIGH_ACCURACY,
            samplingPolicy.intervalMs(samplingContext),
        )
            .setMinUpdateDistanceMeters(samplingPolicy.minDisplacementMeters(samplingContext))
            .setMinUpdateIntervalMillis(samplingPolicy.intervalMs(samplingContext) / 2)
            .build()

        val callback = object : LocationCallback() {
            override fun onLocationResult(result: LocationResult) {
                val loc = result.lastLocation ?: return
                trySend(
                    AgentLocation(
                        latitude = loc.latitude,
                        longitude = loc.longitude,
                        accuracyM = if (loc.hasAccuracy()) loc.accuracy else null,
                        speedMps = if (loc.hasSpeed()) loc.speed else null,
                        headingDeg = if (loc.hasBearing()) loc.bearing else null,
                        altitudeM = if (loc.hasAltitude()) loc.altitude else null,
                        recordedAtEpochMs = loc.time,
                        mockLocationSuspected = MockLocationDetector.isMockSuspected(loc),
                    ),
                )
            }
        }

        client.requestLocationUpdates(request, callback, Looper.getMainLooper())
        awaitClose { client.removeLocationUpdates(callback) }
    }
}
