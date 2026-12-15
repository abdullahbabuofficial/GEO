package com.geosentinel.agent.location

/**
 * Adaptive sampling interface — implementations choose interval / displacement
 * based on motion, battery, and recording mode. Scaffold only; tune later.
 */
interface AdaptiveSamplingPolicy {
    fun intervalMs(context: SamplingContext): Long
    fun minDisplacementMeters(context: SamplingContext): Float
}

data class SamplingContext(
    val recordingTrip: Boolean,
    val estimatedSpeedMps: Double?,
    val batteryPercent: Int?,
    val stationary: Boolean,
)

object DefaultAdaptiveSampling : AdaptiveSamplingPolicy {
    override fun intervalMs(context: SamplingContext): Long = when {
        context.recordingTrip && (context.estimatedSpeedMps ?: 0.0) > 8.0 -> 2_000L
        context.recordingTrip -> 5_000L
        context.stationary -> 30_000L
        else -> 10_000L
    }

    override fun minDisplacementMeters(context: SamplingContext): Float = when {
        context.recordingTrip -> 5f
        context.stationary -> 50f
        else -> 15f
    }
}
