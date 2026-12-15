package com.geosentinel.agent.ui.screens

import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.FiberManualRecord
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier.modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import com.geosentinel.agent.storage.SecureCredentialStore
import com.geosentinel.agent.tracking.TrackingController
import com.geosentinel.agent.tracking.TrackingState
import com.geosentinel.agent.ui.components.PrivacyBanner

@Composable
fun TrackingScreen(
    trackingController: TrackingController,
    credentialStore: SecureCredentialStore,
    onReEnroll: () -> Unit,
) {
    val state by trackingController.state.collectAsState()
    val credentials by credentialStore.credentials.collectAsState()
    val context = LocalContext.current

    // Resume the intended action after permission grant (live vs recording vs resume).
    var pendingAction by remember { mutableStateOf<(() -> Unit)?>(null) }

    val permissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions(),
    ) { grants ->
        val fine = grants[Manifest.permission.ACCESS_FINE_LOCATION] == true
        val action = pendingAction
        pendingAction = null
        if (fine) {
            action?.invoke()
        }
    }

    fun ensurePermissionsThen(start: () -> Unit) {
        val fineGranted = ContextCompat.checkSelfPermission(
            context,
            Manifest.permission.ACCESS_FINE_LOCATION,
        ) == PackageManager.PERMISSION_GRANTED
        if (!fineGranted) {
            pendingAction = start
            val needed = buildList {
                add(Manifest.permission.ACCESS_FINE_LOCATION)
                add(Manifest.permission.ACCESS_COARSE_LOCATION)
                if (Build.VERSION.SDK_INT >= 33) {
                    add(Manifest.permission.POST_NOTIFICATIONS)
                }
            }.toTypedArray()
            permissionLauncher.launch(needed)
        } else {
            start()
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Text("Tracking", style = MaterialTheme.typography.headlineSmall)
        Text(
            "Device: ${credentials?.label ?: "—"}",
            style = MaterialTheme.typography.bodyMedium,
        )
        StatusRow(state)

        PrivacyBanner(
            text = "While tracking is active, Android shows a persistent notification. " +
                "Pause or stop anytime. Trip history is recorded only when you explicitly turn recording on. " +
                "This agent does not claim tamper-proof or guaranteed location accuracy.",
        )

        if (state.mockLocationSuspected) {
            Text(
                "Possible mock / developer location detected. Trust systems may flag this sample.",
                color = MaterialTheme.colorScheme.tertiary,
                style = MaterialTheme.typography.bodyMedium,
            )
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            when (state.phase) {
                TrackingState.Phase.Idle, TrackingState.Phase.Stopped -> {
                    Button(
                        onClick = { ensurePermissionsThen { trackingController.startLive() } },
                        modifier = Modifier.weight(1f),
                    ) { Text("Start live") }
                }
                TrackingState.Phase.Live, TrackingState.Phase.Recording -> {
                    FilledTonalButton(
                        onClick = { trackingController.pause() },
                        modifier = Modifier.weight(1f),
                    ) { Text("Pause") }
                    OutlinedButton(
                        onClick = { trackingController.stop() },
                        modifier = Modifier.weight(1f),
                    ) { Text("Stop") }
                }
                TrackingState.Phase.Paused -> {
                    Button(
                        onClick = { ensurePermissionsThen { trackingController.resume() } },
                        modifier = Modifier.weight(1f),
                    ) { Text("Resume") }
                    OutlinedButton(
                        onClick = { trackingController.stop() },
                        modifier = Modifier.weight(1f),
                    ) { Text("Stop") }
                }
            }
        }

        TripRecordingIndicator(
            recording = state.phase == TrackingState.Phase.Recording,
            onToggle = {
                if (state.phase == TrackingState.Phase.Recording) {
                    trackingController.pauseRecording()
                } else {
                    ensurePermissionsThen { trackingController.startRecording() }
                }
            },
            enabled = state.phase == TrackingState.Phase.Live ||
                state.phase == TrackingState.Phase.Recording ||
                state.phase == TrackingState.Phase.Paused,
        )

        state.lastError?.let {
            Text(it, color = MaterialTheme.colorScheme.error)
        }

        TextButton(
            onClick = {
                trackingController.stop()
                credentialStore.clear()
                onReEnroll()
            },
        ) {
            Text("Clear enrollment credentials")
        }
    }
}

@Composable
private fun StatusRow(state: TrackingState) {
    val label = when (state.phase) {
        TrackingState.Phase.Idle -> "Idle — not sharing"
        TrackingState.Phase.Live -> "Live — volatile presence (≤90s TTL on server)"
        TrackingState.Phase.Recording -> "Live + trip recording (opt-in durable points)"
        TrackingState.Phase.Paused -> "Paused — no new points until resume"
        TrackingState.Phase.Stopped -> "Stopped — live keys should clear server-side"
    }
    Text(label, style = MaterialTheme.typography.titleMedium)
    state.lastFixSummary?.let {
        Text(it, style = MaterialTheme.typography.bodySmall)
    }
}

@Composable
private fun TripRecordingIndicator(
    recording: Boolean,
    onToggle: () -> Unit,
    enabled: Boolean,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        if (recording) {
            Icon(
                imageVector = Icons.Filled.FiberManualRecord,
                contentDescription = "Recording",
                tint = MaterialTheme.colorScheme.error,
            )
            Text("Trip recording ON", style = MaterialTheme.typography.titleSmall)
        } else {
            Text("Trip recording OFF", style = MaterialTheme.typography.titleSmall)
        }
        Button(onClick = onToggle, enabled = enabled) {
            Text(if (recording) "Pause recording" else "Start recording")
        }
    }
    Text(
        "Trip points are stored only when recording is explicitly on. Live presence alone is volatile.",
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}
