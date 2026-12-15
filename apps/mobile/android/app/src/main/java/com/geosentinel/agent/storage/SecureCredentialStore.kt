package com.geosentinel.agent.storage

import android.content.Context
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

data class DeviceCredentials(
    val deviceId: String,
    val deviceToken: String,
    val label: String,
)

/**
 * EncryptedSharedPreferences scaffold for enrollment-bound device credentials.
 * Never log the device token.
 */
class SecureCredentialStore(context: Context) {

    private val prefs = EncryptedSharedPreferences.create(
        context,
        PREFS_NAME,
        MasterKey.Builder(context)
            .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
            .build(),
        EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
        EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM,
    )

    private val _credentials = MutableStateFlow(read())
    val credentials: StateFlow<DeviceCredentials?> = _credentials.asStateFlow()

    fun save(credentials: DeviceCredentials) {
        prefs.edit()
            .putString(KEY_DEVICE_ID, credentials.deviceId)
            .putString(KEY_DEVICE_TOKEN, credentials.deviceToken)
            .putString(KEY_LABEL, credentials.label)
            .apply()
        _credentials.value = credentials
    }

    fun clear() {
        prefs.edit().clear().apply()
        _credentials.value = null
    }

    private fun read(): DeviceCredentials? {
        val id = prefs.getString(KEY_DEVICE_ID, null) ?: return null
        val token = prefs.getString(KEY_DEVICE_TOKEN, null) ?: return null
        val label = prefs.getString(KEY_LABEL, "Android agent") ?: "Android agent"
        return DeviceCredentials(id, token, label)
    }

    companion object {
        private const val PREFS_NAME = "geo_sentinel_secure_creds"
        private const val KEY_DEVICE_ID = "device_id"
        private const val KEY_DEVICE_TOKEN = "device_token"
        private const val KEY_LABEL = "label"
    }
}
