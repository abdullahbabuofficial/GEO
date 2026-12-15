package com.geosentinel.agent.network

/**
 * Conceptual DTOs aligned with contracts/schemas/TelemetryPoint.json
 * and OpenAPI enroll/confirm. Serialization wiring lands with kotlinx.serialization later.
 */
data class TelemetryPointDto(
    val type: String = "telemetry.point",
    val deviceId: String,
    val seq: Long,
    val recordedAt: String,
    val latitude: Double,
    val longitude: Double,
    val accuracyM: Double? = null,
    val speedMps: Double? = null,
    val headingDeg: Double? = null,
    val altitudeM: Double? = null,
    val tripId: String? = null,
    val idempotencyKey: String? = null,
    val mockLocationSuspected: Boolean? = null,
)

data class EnrollmentConfirmRequest(
    val enrollmentToken: String,
    val deviceLabel: String?,
    val platform: String = "android",
)

data class EnrollmentConfirmResult(
    val deviceId: String,
    val deviceToken: String,
)
