package com.geosentinel.agent.ui.navigation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import com.geosentinel.agent.storage.SecureCredentialStore
import com.geosentinel.agent.tracking.TrackingController
import com.geosentinel.agent.ui.screens.EnrollScreen
import com.geosentinel.agent.ui.screens.PermissionsEducationScreen
import com.geosentinel.agent.ui.screens.TrackingScreen

object Routes {
    const val Permissions = "permissions"
    const val Enroll = "enroll"
    const val Tracking = "tracking"
}

@Composable
fun AgentNavHost(
    credentialStore: SecureCredentialStore,
    trackingController: TrackingController,
) {
    val navController = rememberNavController()
    val credentials by credentialStore.credentials.collectAsState()
    val start = if (credentials != null) Routes.Tracking else Routes.Permissions

    NavHost(navController = navController, startDestination = start) {
        composable(Routes.Permissions) {
            PermissionsEducationScreen(
                onContinue = { navController.navigate(Routes.Enroll) { popUpTo(Routes.Permissions) { inclusive = true } } },
            )
        }
        composable(Routes.Enroll) {
            EnrollScreen(
                credentialStore = credentialStore,
                onEnrolled = {
                    navController.navigate(Routes.Tracking) {
                        popUpTo(Routes.Enroll) { inclusive = true }
                    }
                },
            )
        }
        composable(Routes.Tracking) {
            TrackingScreen(
                trackingController = trackingController,
                credentialStore = credentialStore,
                onReEnroll = {
                    navController.navigate(Routes.Enroll) {
                        popUpTo(Routes.Tracking) { inclusive = true }
                    }
                },
            )
        }
    }
}
