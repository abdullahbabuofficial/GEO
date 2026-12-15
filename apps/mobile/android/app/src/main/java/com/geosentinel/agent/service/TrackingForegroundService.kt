package com.geosentinel.agent.service

import android.app.Notification
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import com.geosentinel.agent.GeoSentinelApp
import com.geosentinel.agent.MainActivity
import com.geosentinel.agent.R

/**
 * Visible foreground service while live tracking or trip recording is active.
 * Tracking is never silent — notification copy states that clearly.
 */
class TrackingForegroundService : Service() {

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopForeground(STOP_FOREGROUND_REMOVE)
                stopSelf()
                return START_NOT_STICKY
            }
            else -> {
                val recording = intent?.getBooleanExtra(EXTRA_RECORDING, false) == true
                val notification = buildNotification(recording)
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    ServiceCompat.startForeground(
                        this,
                        NOTIFICATION_ID,
                        notification,
                        ServiceInfo.FOREGROUND_SERVICE_TYPE_LOCATION,
                    )
                } else {
                    startForeground(NOTIFICATION_ID, notification)
                }
            }
        }
        return START_STICKY
    }

    private fun buildNotification(recording: Boolean): Notification {
        val open = PendingIntent.getActivity(
            this,
            0,
            Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val body = if (recording) {
            getString(R.string.notification_recording_body)
        } else {
            getString(R.string.notification_tracking_body)
        }
        return NotificationCompat.Builder(this, GeoSentinelApp.TRACKING_CHANNEL_ID)
            .setContentTitle(getString(R.string.notification_tracking_title))
            .setContentText(body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(body))
            .setSmallIcon(R.drawable.ic_launcher)
            .setContentIntent(open)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .build()
    }

    companion object {
        const val ACTION_START = "com.geosentinel.agent.action.START_TRACKING"
        const val ACTION_STOP = "com.geosentinel.agent.action.STOP_TRACKING"
        const val EXTRA_RECORDING = "recording"
        private const val NOTIFICATION_ID = 4101
    }
}
