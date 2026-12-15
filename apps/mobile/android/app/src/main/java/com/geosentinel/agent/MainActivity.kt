package com.geosentinel.agent

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import com.geosentinel.agent.ui.navigation.AgentNavHost
import com.geosentinel.agent.ui.theme.GeoSentinelTheme

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val app = application as GeoSentinelApp
        setContent {
            GeoSentinelTheme {
                AgentNavHost(
                    credentialStore = app.credentialStore,
                    trackingController = app.trackingController,
                )
            }
        }
    }
}
