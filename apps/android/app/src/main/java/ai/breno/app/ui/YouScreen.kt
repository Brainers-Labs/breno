package ai.breno.app.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import ai.breno.app.core.AppModel
import ai.breno.app.core.WorkspaceSummary
import ai.breno.app.core.userMessage
import kotlinx.coroutines.launch

/**
 * Who you are, which workspace you're in, and switching between them.
 * Workspace administration lives on the web (the control plane).
 */
@Composable
fun YouScreen(model: AppModel) {
    var switching by remember { mutableStateOf<String?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()

    fun switchTo(ws: WorkspaceSummary) {
        if (ws.isActive || switching != null) return
        switching = ws.orgId
        scope.launch {
            try {
                model.switchWorkspace(ws.orgId)
                error = null
            } catch (e: Exception) {
                model.handle(e)
                error = e.userMessage("Couldn't switch workspace.")
            } finally {
                switching = null
            }
        }
    }

    ScreenScaffold(title = "You") {
        Column(
            Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            model.profile?.let { p ->
                BrenoCard {
                    Column {
                        Text(p.name.ifBlank { p.email }, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold, color = Breno.colors.textPrimary)
                        Text(p.email, style = MaterialTheme.typography.bodyMedium, color = Breno.colors.textSecondary)
                    }
                }
            }

            SectionTitle("Workspaces")
            BrenoCard {
                model.workspaces.forEachIndexed { i, ws ->
                    if (i > 0) HorizontalDivider(color = Breno.colors.border)
                    Row(
                        Modifier.fillMaxWidth().clickable(enabled = switching == null) { switchTo(ws) }.padding(vertical = 4.dp).testTag("workspace.${ws.orgId}"),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f)) {
                            Text(ws.name, color = Breno.colors.textPrimary)
                            Text(
                                "${ws.role.replaceFirstChar { it.uppercase() }} · ${ws.sizeLabel} · ${ws.plan.replaceFirstChar { it.uppercase() }}",
                                style = MaterialTheme.typography.labelSmall, color = Breno.colors.textSecondary,
                            )
                        }
                        when {
                            switching == ws.orgId -> CircularProgressIndicator(Modifier.size(18.dp), color = Breno.colors.action, strokeWidth = 2.dp)
                            ws.isActive -> Icon(Icons.Filled.Check, contentDescription = "Active", tint = Breno.colors.action)
                        }
                    }
                }
                error?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = Breno.colors.danger) }
            }

            BrenoCard {
                Text("Invite people, connect tools and manage roles from Breno on the web.", style = MaterialTheme.typography.bodySmall, color = Breno.colors.textSecondary)
            }

            BrenoCard(Modifier.clickable { model.signOut() }.testTag("you.signout")) {
                Text("Sign out", color = Breno.colors.danger)
            }
        }
    }
}
