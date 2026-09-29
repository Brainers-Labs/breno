package ai.breno.app.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

// Breno design tokens (DESIGN.md): 70% neutral (Ivory / Deep, Graphite),
// 20% structural green (Forest), 10% accent (Emerald for actions, Mint for
// intelligence indicators).
@Immutable
data class BrenoColors(
    val canvas: Color,
    val surface: Color,
    val surfaceSubtle: Color,
    val border: Color,
    val textPrimary: Color,
    val textSecondary: Color,
    val action: Color = Color(0xFF176B5B),
    val intelligence: Color = Color(0xFF8FD8BF),
    val forest: Color = Color(0xFF0D2924),
    val danger: Color = Color(0xFFD64545),
)

private val Light = BrenoColors(
    canvas = Color(0xFFF7F8F4),
    surface = Color(0xFFFFFFFF),
    surfaceSubtle = Color(0xFFE8EFEB),
    border = Color(0xFFE5EBE7),
    textPrimary = Color(0xFF161B19),
    textSecondary = Color(0xFF7C8581),
)

private val Dark = BrenoColors(
    canvas = Color(0xFF071412),
    surface = Color(0xFF0D2924),
    surfaceSubtle = Color(0xFF112F29),
    border = Color(0xFF1D3A34),
    textPrimary = Color(0xFFF7F8F4),
    textSecondary = Color(0xFF9BA8A3),
)

val LocalBreno = staticCompositionLocalOf { Light }

object Breno {
    val colors: BrenoColors @Composable get() = LocalBreno.current
}

@Composable
fun BrenoTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    val c = if (dark) Dark else Light
    val scheme = if (dark) {
        darkColorScheme(
            primary = c.action, onPrimary = Color.White, secondary = c.intelligence, onSecondary = c.forest,
            background = c.canvas, onBackground = c.textPrimary, surface = c.canvas, onSurface = c.textPrimary,
            surfaceContainer = c.surface, surfaceContainerLow = c.surface, surfaceContainerLowest = c.surface,
            surfaceContainerHigh = c.surfaceSubtle, surfaceContainerHighest = c.surfaceSubtle, surfaceVariant = c.surfaceSubtle, onSurfaceVariant = c.textSecondary,
            secondaryContainer = c.surfaceSubtle, onSecondaryContainer = c.intelligence,
            outline = c.border, outlineVariant = c.border, error = c.danger,
        )
    } else {
        lightColorScheme(
            primary = c.action, onPrimary = Color.White, secondary = c.forest, onSecondary = Color.White,
            background = c.canvas, onBackground = c.textPrimary, surface = c.canvas, onSurface = c.textPrimary,
            surfaceContainer = c.surface, surfaceContainerLow = c.surface, surfaceContainerLowest = c.surface,
            surfaceContainerHigh = c.surfaceSubtle, surfaceContainerHighest = c.surfaceSubtle, surfaceVariant = c.surfaceSubtle, onSurfaceVariant = c.textSecondary,
            secondaryContainer = c.surfaceSubtle, onSecondaryContainer = c.action,
            outline = c.border, outlineVariant = c.border, error = c.danger,
        )
    }
    CompositionLocalProvider(LocalBreno provides c) {
        MaterialTheme(colorScheme = scheme, content = content)
    }
}
