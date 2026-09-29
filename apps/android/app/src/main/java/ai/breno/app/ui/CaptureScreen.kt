package ai.breno.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import ai.breno.app.core.AppModel
import ai.breno.app.core.Ignored
import ai.breno.app.core.RememberRequest
import ai.breno.app.core.userMessage
import kotlinx.coroutines.launch
import java.util.UUID

/**
 * Hear something → capture it → Breno remembers. Text, voice or a photo;
 * private to you unless you choose to share it with the workspace.
 */
@Composable
fun CaptureScreen(model: AppModel) {
    var text by rememberSaveable { mutableStateOf("") }
    var share by rememberSaveable { mutableStateOf(false) }
    var saving by remember { mutableStateOf(false) }
    var status by remember { mutableStateOf<String?>(null) }
    var failed by remember { mutableStateOf(false) }
    val focus = LocalFocusManager.current
    val keyboard = LocalSoftwareKeyboardController.current
    val scope = rememberCoroutineScope()

    fun save() {
        val note = text.trim()
        focus.clearFocus() // let the confirmation show
        keyboard?.hide()
        saving = true
        scope.launch {
            try {
                model.api.post<RememberRequest, Ignored>(
                    "intelligence/memory/remember",
                    RememberRequest(
                        key = "note:${UUID.randomUUID()}",
                        value = mapOf("text" to note, "source" to "android_capture"),
                        scope = if (share) "workspace" else "private",
                    ),
                )
                text = ""
                failed = false
                status = if (share) "Remembered and shared with your workspace." else "Remembered — only you can see it."
            } catch (e: Exception) {
                model.handle(e)
                failed = true
                status = e.userMessage("Couldn't save that.")
            } finally {
                saving = false
            }
        }
    }

    ScreenScaffold(title = "Capture") {
        Column(
            Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Text("Tell Breno something worth remembering — a decision, a promise, a fact.", color = Breno.colors.textSecondary)

            OutlinedTextField(
                value = text, onValueChange = { text = it },
                placeholder = { Text("“Ahmed agreed the API deadline is October 12.”") },
                shape = RoundedCornerShape(18.dp), colors = fieldColors(),
                modifier = Modifier.fillMaxWidth().heightIn(min = 160.dp).testTag("capture.input"),
            )

            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                MicButton(
                    model,
                    onText = { spoken -> text = if (text.isEmpty()) spoken else "$text $spoken"; status = null },
                    onError = { status = it; failed = true },
                )
                Text("Hold to speak", style = MaterialTheme.typography.bodySmall, color = Breno.colors.textSecondary)
                Spacer(Modifier.weight(1f))
                PhotoButton(
                    model,
                    onText = { read -> text = if (text.isEmpty()) read else "$text\n\n$read"; status = null },
                    onError = { status = it; failed = true },
                )
            }

            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    "Share with everyone in ${model.activeWorkspace?.name ?: "this workspace"}",
                    style = MaterialTheme.typography.bodyMedium, color = Breno.colors.textPrimary, modifier = Modifier.weight(1f),
                )
                Switch(
                    checked = share, onCheckedChange = { share = it },
                    colors = SwitchDefaults.colors(
                        checkedTrackColor = Breno.colors.action, checkedThumbColor = Color.White,
                        uncheckedTrackColor = Breno.colors.surfaceSubtle, uncheckedThumbColor = Breno.colors.textSecondary,
                        uncheckedBorderColor = Breno.colors.border,
                    ),
                    modifier = Modifier.testTag("capture.share"),
                )
            }

            if (model.isReadOnly) {
                Text(
                    "You have view-only access to this workspace, so you can't add to its memory.",
                    style = MaterialTheme.typography.bodySmall, color = Breno.colors.textSecondary,
                )
            }

            PrimaryButton(
                "Remember this", onClick = ::save, busy = saving,
                enabled = !model.isReadOnly && text.isNotBlank(), modifier = Modifier.testTag("capture.save"),
            )

            status?.let {
                Text(it, style = MaterialTheme.typography.bodySmall, color = if (failed) Breno.colors.danger else Breno.colors.action, modifier = Modifier.testTag("capture.status"))
            }
        }
    }
}
