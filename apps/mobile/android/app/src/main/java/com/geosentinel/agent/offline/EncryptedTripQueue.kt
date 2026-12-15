package com.geosentinel.agent.offline

import android.content.Context
import androidx.room.Dao

import androidx.room.Database
import androidx.room.Entity
import androidx.room.Insert
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.security.crypto.EncryptedFile
import androidx.security.crypto.MasterKey
import java.io.File
import java.util.UUID

/**
 * Room-backed queue with EncryptedFile export stub for durable offline trip points.
 * Payload ciphertext strategy can be tightened once field keys are distributed.
 */
class EncryptedTripQueue(context: Context) : TripQueue {

    private val db = Room.databaseBuilder(
        context.applicationContext,
        TripQueueDatabase::class.java,
        "geo_trip_queue.db",
    ).build()

    private val masterKey = MasterKey.Builder(context)
        .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
        .build()

    private val exportDir = File(context.filesDir, "trip_queue_export").also { it.mkdirs() }

    override suspend fun enqueue(point: QueuedTripPoint) {
        db.dao().insert(
            TripPointEntity(
                id = point.id.ifBlank { UUID.randomUUID().toString() },
                payloadJson = point.payloadJson,
                createdAtEpochMs = point.createdAtEpochMs,
            ),
        )
    }

    override suspend fun peekBatch(limit: Int): List<QueuedTripPoint> =
        db.dao().peek(limit).map {
            QueuedTripPoint(it.id, it.payloadJson, it.createdAtEpochMs)
        }

    override suspend fun acknowledge(ids: List<String>) {
        if (ids.isEmpty()) return
        db.dao().deleteByIds(ids)
    }

    override suspend fun pendingCount(): Int = db.dao().count()

    /** Optional encrypted file dump for support / forensic handoff — not used in hot path. */
    fun exportEncryptedSnapshot(
        context: Context,
        jsonBlob: String,
        name: String = "queue-${System.currentTimeMillis()}.bin",
    ) {
        val file = File(exportDir, name)
        val encrypted = EncryptedFile.Builder(
            context,
            file,
            masterKey,
            EncryptedFile.FileEncryptionScheme.AES256_GCM_HKDF_4KB,
        ).build()
        encrypted.openFileOutput().use { out ->
            out.write(jsonBlob.toByteArray(Charsets.UTF_8))
        }
    }
}

@Entity(tableName = "queued_trip_points")
data class TripPointEntity(
    @PrimaryKey val id: String,
    val payloadJson: String,
    val createdAtEpochMs: Long,
)

@Dao
interface TripPointDao {
    @Insert
    suspend fun insert(entity: TripPointEntity)

    @Query("SELECT * FROM queued_trip_points ORDER BY createdAtEpochMs ASC LIMIT :limit")
    suspend fun peek(limit: Int): List<TripPointEntity>

    @Query("DELETE FROM queued_trip_points WHERE id IN (:ids)")
    suspend fun deleteByIds(ids: List<String>)

    @Query("SELECT COUNT(*) FROM queued_trip_points")
    suspend fun count(): Int
}

@Database(entities = [TripPointEntity::class], version = 1, exportSchema = false)
abstract class TripQueueDatabase : RoomDatabase() {
    abstract fun dao(): TripPointDao
}
