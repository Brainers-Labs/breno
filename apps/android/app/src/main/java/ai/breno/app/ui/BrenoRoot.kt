package ai.breno.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AddCircle
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Verified
import androidx.compose.material.icons.filled.WbTwilight
import androidx.compose.material.icons.outlined.AccountCircle
import androidx.compose.material.icons.outlined.AddCircleOutline
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.Verified
import androidx.compose.material.icons.outlined.WbTwilight
import androidx.compose.material.icons.filled.AccountCircle
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.testTag
import ai.breno.app.core.AppModel

private enum class Tab(val label: String, val icon: ImageVector, val selectedIcon: ImageVector) {
    Home("Home", Icons.Outlined.WbTwilight, Icons.Filled.WbTwilight),
    Ask("Ask", Icons.Outlined.AutoAwesome, Icons.Filled.AutoAwesome),
    Capture("Capture", Icons.Outlined.AddCircleOutline, Icons.Filled.AddCircle),
    Approvals("Approvals", Icons.Outlined.Verified, Icons.Filled.Verified),
    You("You", Icons.Outlined.AccountCircle, Icons.Filled.AccountCircle),
}

@Composable
fun BrenoRoot(model: AppModel) {
    Box(Modifier.fillMaxSize().background(Breno.colors.canvas)) {
        when (model.phase) {
            AppModel.Phase.Launching -> CircularProgressIndicator(Modifier.align(Alignment.Center), color = Breno.colors.action)
            AppModel.Phase.SignedOut -> SignInScreen(model)
            AppModel.Phase.SignedIn -> SignedIn(model)
        }
    }
}

@Composable
private fun SignedIn(model: AppModel) {
    var tab by rememberSaveable { mutableStateOf(Tab.Home) }
    Scaffold(
        containerColor = Breno.colors.canvas,
        bottomBar = {
            NavigationBar(containerColor = Breno.colors.surface) {
                Tab.entries.forEach { t ->
                    NavigationBarItem(
                        selected = tab == t,
                        onClick = { tab = t },
                        icon = { Icon(if (tab == t) t.selectedIcon else t.icon, contentDescription = null) },
                        label = { Text(t.label) },
                        colors = NavigationBarItemDefaults.colors(
                            selectedIconColor = Breno.colors.action,
                            selectedTextColor = Breno.colors.action,
                            indicatorColor = Breno.colors.surfaceSubtle,
                            unselectedIconColor = Breno.colors.textPrimary,
                            unselectedTextColor = Breno.colors.textPrimary,
                        ),
                        modifier = Modifier.testTag("tab.${t.name.lowercase()}"),
                    )
                }
            }
        },
    ) { padding ->
        Box(Modifier.fillMaxSize().padding(padding).consumeWindowInsets(padding)) {
            // Reload every screen when the workspace changes.
            key(model.workspaceEpoch) {
                when (tab) {
                    Tab.Home -> HomeScreen(model, openApprovals = { tab = Tab.Approvals })
                    Tab.Ask -> AskScreen(model)
                    Tab.Capture -> CaptureScreen(model)
                    Tab.Approvals -> ApprovalsScreen(model)
                    Tab.You -> YouScreen(model)
                }
            }
        }
    }
}
