package com.geosentinel.agent.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

private val DeepInk = Color(0xFF0B1F2A)
private val Seafoam = Color(0xFF3D8B7A)
private val Mist = Color(0xFFF4F7F6)
private val Slate = Color(0xFF1C2E38)
private val WarningAmber = Color(0xFFC47A2C)

private val LightColors = lightColorScheme(
    primary = Seafoam,
    onPrimary = Mist,
    secondary = Slate,
    onSecondary = Mist,
    background = Mist,
    onBackground = DeepInk,
    surface = Color.White,
    onSurface = DeepInk,
    error = Color(0xFFB3261E),
    tertiary = WarningAmber,
)

private val DarkColors = darkColorScheme(
    primary = Seafoam,
    onPrimary = DeepInk,
    secondary = Mist,
    onSecondary = DeepInk,
    background = DeepInk,
    onBackground = Mist,
    surface = Slate,
    onSurface = Mist,
    error = Color(0xFFF2B8B5),
    tertiary = WarningAmber,
)

@Composable
fun GeoSentinelTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) {
    MaterialTheme(
        colorScheme = if (darkTheme) DarkColors else LightColors,
        content = content,
    )
}
