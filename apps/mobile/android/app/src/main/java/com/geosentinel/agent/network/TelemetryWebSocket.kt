package com.geosentinel.agent.network

import com.geosentinel.agent.BuildConfig
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONObject
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference

/**
 * Scaffold for authenticated /ws/v1/telemetry.
 * Auth: device credential header (exact scheme finalized with ingest-gateway).
 */
class TelemetryWebSocket(
    private val http: OkHttpClient = OkHttpClient.Builder()
        .pingInterval(20, TimeUnit.SECONDS)
        .build(),
    private val wsBase: String = BuildConfig.INGEST_WS_BASE,
) {
    private val socket = AtomicReference<WebSocket?>(null)

    fun connect(deviceId: String, deviceToken: String, listener: Listener) {
        disconnect()
        val request = Request.Builder()
            .url(wsBase)
            .header("Authorization", "Bearer $deviceToken")
            .header("X-Geo-Device-Id", deviceId)
            .build()
        val ws = http.newWebSocket(request, object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                listener.onOpen()
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                listener.onMessage(text)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                listener.onFailure(t)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                listener.onClosed(code, reason)
            }
        })
        socket.set(ws)
    }

    fun sendPoint(point: TelemetryPointDto): Boolean {
        val ws = socket.get() ?: return false
        val json = JSONObject()
            .put("type", point.type)
            .put("device_id", point.deviceId)
            .put("seq", point.seq)
            .put("recorded_at", point.recordedAt)
            .put("latitude", point.latitude)
            .put("longitude", point.longitude)
        point.accuracyM?.let { json.put("accuracy_m", it) }
        point.speedMps?.let { json.put("speed_mps", it) }
        point.headingDeg?.let { json.put("heading_deg", it) }
        point.altitudeM?.let { json.put("altitude_m", it) }
        point.tripId?.let { json.put("trip_id", it) }
        point.idempotencyKey?.let { json.put("idempotency_key", it) }
        return ws.send(json.toString())
    }

    fun disconnect() {
        socket.getAndSet(null)?.close(1000, "client_stop")
    }

    interface Listener {
        fun onOpen()
        fun onMessage(text: String)
        fun onFailure(error: Throwable)
        fun onClosed(code: Int, reason: String)
    }
}
