package com.geosentinel.agent.ui.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier.Modifier
import androidx.compose.ui.unit.dp
import com.geosentinel.agent.ui.components.PrivacyBanner

@Composable
fun PermissionsEducationScreen(
    onContinue: () -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Text(
            text = "GEO Sentinel Agent",
            style = MaterialTheme.typography.headlineMedium,
        )
        Text(
            text = "Location sharing is visible, permission-based, and revocable",
            style = MaterialTheme.typography.titleMedium,
            color = MaterialTheme.colorScheme.primary,
        )
        Text(
            text = "This app shares your device location with the GEO Sentinel owner " +
                "only after you enroll and grant Android location permission. " +
                "While tracking is on, a persistent notification stays visible so sharing is never silent.",
            style = MaterialTheme.typography.bodyLarge,
        )
        PrivacyBanner(
            text = "Location signals can be spoofed, blocked, or inaccurate. " +
                "GEO Sentinel does not claim tamper-proof tracking. " +
                "You can pause, stop, or revoke enrollment at any time.",
        )
        Text(
            text = "What we ask for",
            style = MaterialTheme.typography.titleSmall,
        )
        Text("• Precise location — while you choose to share live presence")
        Text("• Background location — only if you keep sharing after leaving the app")
        Text("• Notifications — so the tracking indicator remains visible")
        Spacer(modifier = Modifier.height(8.dp))
        Button(
            onClick = onContinue,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text("I understand — continue to enroll")
        }
        TextButton(onClick = { /* stay; user can leave app */ }) {
            Text("Not now")
        }
    }
}
