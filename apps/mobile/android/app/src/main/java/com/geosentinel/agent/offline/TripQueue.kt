package com.geosentinel.agent.offline

/**
 * Offline encrypted trip queue interface.
 * Points buffered when the ingest WebSocket is unavailable; flushed after reconnect.
 */
interface TripQueue {
    suspend fun enqueue(point: QueuedTripPoint)
    suspend fun peekBatch(limit: Int = 50): List<QueuedTripPoint>
    suspend fun acknowledge(ids: List<String>)
    suspend fun pendingCount(): Int
}

data class QueuedTripPoint(
    val id: String,
    val payloadJson: String,
    val createdAtEpochMs: Long,
)
