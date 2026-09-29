package ai.breno.app.ui

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.scale
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import ai.breno.app.core.AppModel
import ai.breno.app.core.Transcript
import ai.breno.app.core.VoiceRecorder
import ai.breno.app.core.userMessage
import kotlinx.coroutines.launch

/**
 * Hold to talk: records while pressed, then sends the audio to
 * /voice/transcribe and hands back the text.
 */
@Composable
fun MicButton(model: AppModel, onText: (String) -> Unit, onError: (String) -> Unit) {
    val context = LocalContext.current
    val haptics = LocalHapticFeedback.current
    val recorder = remember { VoiceRecorder(context.applicationContext) }
    var recording by remember { mutableStateOf(false) }
    var transcribing by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val scale by animateFloatAsState(if (recording) 1.12f else 1f, label = "mic")

    val permission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        // Once granted, the next press records.
        if (!granted) onError("Allow microphone access in Settings to use voice.")
    }

    Box(
        contentAlignment = Alignment.Center,
        modifier = Modifier
            .size(44.dp)
            .scale(scale)
            .background(if (recording) Breno.colors.intelligence else Breno.colors.surfaceSubtle, CircleShape)
            .semantics {
                role = Role.Button
                contentDescription = if (recording) "Recording — release to stop" else "Hold to talk"
            }
            .pointerInput(transcribing) {
                detectTapGestures(onPress = {
                    if (transcribing) return@detectTapGestures
                    val granted = ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED
                    if (!granted) {
                        permission.launch(Manifest.permission.RECORD_AUDIO)
                        return@detectTapGestures
                    }
                    if (!recorder.start()) {
                        onError("Couldn't start the microphone.")
                        return@detectTapGestures
                    }
                    recording = true
                    haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                    tryAwaitRelease()
                    recording = false
                    val file = recorder.stop() ?: return@detectTapGestures
                    scope.launch {
                        transcribing = true
                        try {
                            val t: Transcript = model.api.upload("voice/transcribe", file, "audio/mp4")
                            val text = t.text.trim()
                            if (text.isEmpty()) onError("Didn't catch that — try again.") else onText(text)
                        } catch (e: Exception) {
                            model.handle(e)
                            onError(e.userMessage("Voice isn't available right now."))
                        } finally {
                            transcribing = false
                            file.delete()
                        }
                    }
                })
            },
    ) {
        if (transcribing) CircularProgressIndicator(Modifier.size(20.dp), color = Breno.colors.action, strokeWidth = 2.dp)
        else Icon(Icons.Filled.Mic, contentDescription = null, tint = if (recording) Breno.colors.forest else Breno.colors.textPrimary)
    }
}
