package com.geosentinel.agent

import com.geosentinel.agent.location.DefaultAdaptiveSampling
import com.geosentinel.agent.location.SamplingContext
import org.junit.Assert.assertTrue
import org.junit.Test

class AdaptiveSamplingTest {
    @Test
    fun recordingUsesFasterIntervalThanStationaryLive() {
        val policy = DefaultAdaptiveSampling
        val recording = policy.intervalMs(
            SamplingContext(
                recordingTrip = true,
                estimatedSpeedMps = 1.0,
                batteryPercent = 80,
                stationary = false,
            ),
        )
        val stationary = policy.intervalMs(
            SamplingContext(
                recordingTrip = false,
                estimatedSpeedMps = 0.0,
                batteryPercent = 80,
                stationary = true,
            ),
        )
        assertTrue(recording < stationary)
    }
}
