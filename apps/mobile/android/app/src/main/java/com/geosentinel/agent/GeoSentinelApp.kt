package com.geosentinel.agent

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import android.os.Build
import com.geosentinel.agent.offline.EncryptedTripQueue
import com.geosentinel.agent.storage.SecureCredentialStore
import com.geosentinel.agent.tracking.TrackingController

class GeoSentinelApp : Application() {

    lateinit var credentialStore: SecureCredentialStore
        private set

    lateinit var tripQueue: EncryptedTripQueue
        private set

    lateinit var trackingController: TrackingController
        private set

    override fun onCreate() {
        super.onCreate()
        ensureTrackingChannel()
        credentialStore = SecureCredentialStore(this)
        tripQueue = EncryptedTripQueue(this)
        trackingController = TrackingController(
            app = this,
            credentialStore = credentialStore,
            tripQueue = tripQueue,
        )
    }

    private fun ensureTrackingChannel() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val manager = getSystemService(NotificationManager::class.java) ?: return
        val channel = NotificationChannel(
            TRACKING_CHANNEL_ID,
            getString(R.string.notification_channel_tracking),
            NotificationManager.IMPORTANCE_LOW,
        ).apply {
            description =
                "Shown whenever this device shares location with GEO Sentinel. Tracking is never silent."
        }
        manager.createNotificationChannel(channel)
    }

    companion object {
        const val TRACKING_CHANNEL_ID = "geo_sentinel_tracking"
    }
}
