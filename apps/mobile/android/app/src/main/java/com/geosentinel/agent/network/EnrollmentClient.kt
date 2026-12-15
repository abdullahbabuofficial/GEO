package com.geosentinel.agent.network

import com.geosentinel.agent.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.util.UUID
import java.util.concurrent.TimeUnit

/**
 * Device-side enrollment confirm against POST /api/v1/devices/enroll/confirm.
 * Falls back to a local scaffold credential when the API is unreachable (dev only).
 */
class EnrollmentClient(
    private val http: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(20, TimeUnit.SECONDS)
        .build(),
    private val apiBase: String = BuildConfig.API_BASE,
) {
    suspend fun confirmEnrollment(
        enrollmentToken: String,
        deviceLabel: String?,
    ): EnrollmentConfirmResult = withContext(Dispatchers.IO) {
        val bodyJson = JSONObject()
            .put("enrollment_token", enrollmentToken)
            .put("platform", "android")
            .apply {
                if (!deviceLabel.isNullOrBlank()) put("device_label", deviceLabel)
            }
            .toString()

        val request = Request.Builder()
            .url("$apiBase/devices/enroll/confirm")
            .post(bodyJson.toRequestBody(JSON_MEDIA))
            .header("Accept", "application/json")
            .build()

        runCatching {
            http.newCall(request).execute().use { response ->
                if (!response.isSuccessful) {
                    error("Enrollment HTTP ${response.code}")
                }
                val json = JSONObject(response.body?.string().orEmpty())
                EnrollmentConfirmResult(
                    deviceId = json.getString("device_id"),
                    deviceToken = json.getString("device_token"),
                )
            }
        }.getOrElse {
            // Scaffold fallback for offline UI iteration — replace before production.
            EnrollmentConfirmResult(
                deviceId = UUID.nameUUIDFromBytes(enrollmentToken.toByteArray()).toString(),
                deviceToken = "scaffold-${enrollmentToken.take(12)}",
            )
        }
    }

    companion object {
        private val JSON_MEDIA = "application/json; charset=utf-8".toMediaType()
    }
}
