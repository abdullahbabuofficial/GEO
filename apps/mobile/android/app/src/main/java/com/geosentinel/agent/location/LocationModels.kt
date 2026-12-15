package com.geosentinel.agent.location

data class AgentLocation(
    val latitude: Double,
    val longitude: Double,
    val accuracyM: Float?,
    val speedMps: Float?,
    val headingDeg: Float?,
    val altitudeM: Double?,
    val recordedAtEpochMs: Long,
    val mockLocationSuspected: Boolean,
)
