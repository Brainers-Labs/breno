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

// Breno design tokens (DESIGN.md): 70% neutral (Warm Cream / Obsidian, Zinc),
// 20% structural & atmosphere (Deep Zinc, Amber/Lavender Aurora), 10% accent (Sunset Flame for actions, Amber for
// intelligence indicators).
@Immutable
data class BrenoColors(
    val canvas: Color,
    val surface: Color,
    val surfaceSubtle: Color,
    val border: Color,
    val textPrimary: Color,
    val textSecondary: Color,
    val action: Color = Color(0xFFEA580C),
    val intelligence: Color = Color(0xFFF59E0B),
    val lavender: Color = Color(0xFFC4B5FD),
    val forest: Color = Color(0xFF18181B),
    val danger: Color = Color(0xFFD64545),
)

private val Light = BrenoColors(
    canvas = Color(0xFFFFFDF7),
    surface = Color(0xFFFFFFFF),
    surfaceSubtle = Color(0xFFF4F4F5),
    border = Color(0xFFE4E4E7),
    textPrimary = Color(0xFF18181B),
    textSecondary = Color(0xFF71717A),
)

private val Dark = BrenoColors(
    canvas = Color(0xFF09090B),
    surface = Color(0xFF18181B),
    surfaceSubtle = Color(0xFF27272A),
    border = Color(0xFF27272A),
    textPrimary = Color(0xFFFAFAFA),
    textSecondary = Color(0xFFA1A1AA),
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
