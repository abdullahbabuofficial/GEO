package com.geosentinel.agent.network

import com.geosentinel.agent.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.io.IOException
import java.util.UUID
import java.util.concurrent.TimeUnit

/**
 * Device-side enrollment confirm against POST /api/v1/devices/enroll/confirm.
 * Offline scaffold fallback is DEBUG-only and only for transport failures —
 * HTTP/parse errors never synthesize credentials.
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

        try {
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
        } catch (err: IOException) {
            if (!BuildConfig.DEBUG) throw err
            // DEBUG-only offline UI scaffold — never used for HTTP/parse failures.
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
