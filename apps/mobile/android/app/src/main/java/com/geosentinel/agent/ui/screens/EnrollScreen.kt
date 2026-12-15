package com.geosentinel.agent.ui.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier.modifier
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import com.geosentinel.agent.network.EnrollmentClient
import com.geosentinel.agent.storage.DeviceCredentials
import com.geosentinel.agent.storage.SecureCredentialStore
import com.geosentinel.agent.ui.components.PrivacyBanner
import kotlinx.coroutines.launch

@Composable
fun EnrollScreen(
    credentialStore: SecureCredentialStore,
    onEnrolled: () -> Unit,
    enrollmentClient: EnrollmentClient = EnrollmentClient(),
) {
    var token by remember { mutableStateOf("") }
    var deviceLabel by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Text("Enroll this device", style = MaterialTheme.typography.headlineSmall)
        Text(
            "Enter the enrollment code from the owner console (or paste a QR payload). " +
                "Enrollment binds this device; tracking stays off until you start it.",
            style = MaterialTheme.typography.bodyMedium,
        )
        PrivacyBanner(
            text = "Enrollment is revocable by the owner and by clearing credentials here. " +
                "Sharing location requires a separate, explicit Start action.",
        )
        OutlinedTextField(
            value = token,
            onValueChange = { token = it.trim() },
            label = { Text("Enrollment code / QR token") },
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Characters),
            enabled = !busy,
        )
        OutlinedTextField(
            value = deviceLabel,
            onValueChange = { deviceLabel = it },
            label = { Text("Device label (optional)") },
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
            enabled = !busy,
        )
        error?.let {
            Text(it, color = MaterialTheme.colorScheme.error)
        }
        Button(
            onClick = {
                if (token.isBlank()) {
                    error = "Paste an enrollment code first."
                    return@Button
                }
                busy = true
                error = null
                scope.launch {
                    runCatching {
                        enrollmentClient.confirmEnrollment(
                            enrollmentToken = token,
                            deviceLabel = deviceLabel.ifBlank { null },
                        )
                    }.onSuccess { result ->
                        credentialStore.save(
                            DeviceCredentials(
                                deviceId = result.deviceId,
                                deviceToken = result.deviceToken,
                                label = deviceLabel.ifBlank { "Android agent" },
                            ),
                        )
                        busy = false
                        onEnrolled()
                    }.onFailure { ex ->
                        busy = false
                        error = ex.message ?: "Enrollment failed"
                    }
                }
            },
            enabled = !busy,
            modifier = Modifier.fillMaxWidth(),
        ) {
            if (busy) CircularProgressIndicator() else Text("Confirm enrollment")
        }
        Text(
            "QR scanning: scaffold accepts pasted QR payload text. Wire CameraX / ML Kit in a later pass.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}
