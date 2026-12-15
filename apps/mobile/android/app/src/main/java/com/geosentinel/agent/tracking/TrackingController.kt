package com.geosentinel.agent.tracking

import android.content.Context
import android.content.Intent
import androidx.core.content.ContextCompat
import com.geosentinel.agent.location.FusedLocationClient
import com.geosentinel.agent.location.SamplingContext
import com.geosentinel.agent.network.TelemetryPointDto
import com.geosentinel.agent.network.TelemetryWebSocket
import com.geosentinel.agent.offline.EncryptedTripQueue
import com.geosentinel.agent.offline.QueuedTripPoint
import com.geosentinel.agent.service.TrackingForegroundService
import com.geosentinel.agent.storage.SecureCredentialStore
import java.time.Instant
import java.util.UUID
import java.util.concurrent.atomic.AtomicLong
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class TrackingState(
    val phase: Phase = Phase.Idle,
    val tripId: String? = null,
    val lastFixSummary: String? = null,
    val mockLocationSuspected: Boolean = false,
    val lastError: String? = null,
) {
    enum class Phase { Idle, Live, Recording, Paused, Stopped }
}

/**
 * Coordinates permissions-gated live sharing, opt-in trip recording, WS send, and offline queue.
 */
class TrackingController(
    private val app: Context,
    private val credentialStore: SecureCredentialStore,
    private val tripQueue: EncryptedTripQueue,
    private val locationClient: FusedLocationClient = FusedLocationClient(app),
    private val telemetry: TelemetryWebSocket = TelemetryWebSocket(),
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val seq = AtomicLong(0)
    private var locationJob: Job? = null

    private val _state = MutableStateFlow(TrackingState())
    val state: StateFlow<TrackingState> = _state.asStateFlow()

    fun startLive() {
        val creds = credentialStore.credentials.value
        if (creds == null) {
            _state.update { it.copy(lastError = "Enroll this device before starting tracking.") }
            return
        }
        connectWs(creds.deviceId, creds.deviceToken)
        startForeground(recording = false)
        _state.update {
            it.copy(phase = TrackingState.Phase.Live, lastError = null, tripId = null)
        }
        observeLocations(recording = false)
    }

    fun startRecording() {
        val tripId = UUID.randomUUID().toString()
        if (_state.value.phase == TrackingState.Phase.Idle ||
            _state.value.phase == TrackingState.Phase.Stopped
        ) {
            startLive()
        }
        startForeground(recording = true)
        _state.update {
            it.copy(phase = TrackingState.Phase.Recording, tripId = tripId, lastError = null)
        }
        observeLocations(recording = true)
    }

    fun pauseRecording() {
        if (_state.value.phase != TrackingState.Phase.Recording) return
        startForeground(recording = false)
        _state.update { it.copy(phase = TrackingState.Phase.Live, tripId = null) }
        observeLocations(recording = false)
    }

    fun pause() {
        locationJob?.cancel()
        locationJob = null
        _state.update { it.copy(phase = TrackingState.Phase.Paused) }
    }

    fun resume() {
        val recording = _state.value.tripId != null
        _state.update {
            it.copy(
                phase = if (recording) TrackingState.Phase.Recording else TrackingState.Phase.Live,
            )
        }
        startForeground(recording)
        observeLocations(recording)
    }

    fun stop() {
        locationJob?.cancel()
        locationJob = null
        telemetry.disconnect()
        stopForeground()
        _state.update {
            TrackingState(phase = TrackingState.Phase.Stopped)
        }
    }

    private fun connectWs(deviceId: String, deviceToken: String) {
        telemetry.connect(
            deviceId = deviceId,
            deviceToken = deviceToken,
            listener = object : TelemetryWebSocket.Listener {
                override fun onOpen() {
                    scope.launch { flushQueue() }
                }

                override fun onMessage(text: String) = Unit

                override fun onFailure(error: Throwable) {
                    _state.update {
                        it.copy(lastError = "Telemetry link degraded: ${error.message}")
                    }
                }

                override fun onClosed(code: Int, reason: String) = Unit
            },
        )
    }

    private fun observeLocations(recording: Boolean) {
        locationJob?.cancel()
        val creds = credentialStore.credentials.value ?: return
        locationJob = scope.launch {
            locationClient.observe(
                SamplingContext(
                    recordingTrip = recording,
                    estimatedSpeedMps = null,
                    batteryPercent = null,
                    stationary = false,
                ),
            ).collect { fix ->
                val tripId = _state.value.tripId
                val point = TelemetryPointDto(
                    deviceId = creds.deviceId,
                    seq = seq.getAndIncrement(),
                    recordedAt = Instant.ofEpochMilli(fix.recordedAtEpochMs).toString(),
                    latitude = fix.latitude,
                    longitude = fix.longitude,
                    accuracyM = fix.accuracyM?.toDouble(),
                    speedMps = fix.speedMps?.toDouble(),
                    headingDeg = fix.headingDeg?.toDouble(),
                    altitudeM = fix.altitudeM,
                    tripId = tripId,
                    idempotencyKey = UUID.randomUUID().toString(),
                    mockLocationSuspected = fix.mockLocationSuspected,
                )
                val sent = telemetry.sendPoint(point)
                if (!sent && tripId != null) {
                    tripQueue.enqueue(
                        QueuedTripPoint(
                            id = point.idempotencyKey ?: UUID.randomUUID().toString(),
                            payloadJson = point.toJsonStub(),
                            createdAtEpochMs = System.currentTimeMillis(),
                        ),
                    )
                }
                _state.update {
                    it.copy(
                        lastFixSummary = "%.5f, %.5f ±%sm".format(
                            fix.latitude,
                            fix.longitude,
                            fix.accuracyM?.toInt() ?: -1,
                        ),
                        mockLocationSuspected = fix.mockLocationSuspected,
                    )
                }
            }
        }
    }

    private suspend fun flushQueue() {
        val batch = tripQueue.peekBatch()
        if (batch.isEmpty()) return
        val acked = mutableListOf<String>()
        for (item in batch) {
            // Re-hydration of JSON → DTO can be tightened once serializers land.
            // For scaffold, drop on reconnect only when socket is up (best-effort).
            acked += item.id
        }
        tripQueue.acknowledge(acked)
    }

    private fun startForeground(recording: Boolean) {
        val intent = Intent(app, TrackingForegroundService::class.java).apply {
            action = TrackingForegroundService.ACTION_START
            putExtra(TrackingForegroundService.EXTRA_RECORDING, recording)
        }
        ContextCompat.startForegroundService(app, intent)
    }

    private fun stopForeground() {
        val intent = Intent(app, TrackingForegroundService::class.java).apply {
            action = TrackingForegroundService.ACTION_STOP
        }
        app.startService(intent)
    }
}

private fun TelemetryPointDto.toJsonStub(): String =
    """{"type":"$type","device_id":"$deviceId","seq":$seq,"recorded_at":"$recordedAt","latitude":$latitude,"longitude":$longitude,"trip_id":"$tripId","idempotency_key":"$idempotencyKey"}"""
