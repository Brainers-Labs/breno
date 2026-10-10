package ai.breno.app.ui

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CameraAlt
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import ai.breno.app.core.AppModel
import ai.breno.app.core.PhotoDescription
import ai.breno.app.core.userMessage
import kotlinx.coroutines.launch
import java.io.File
import java.io.FileOutputStream

/**
 * Tap to add a photo: the camera, or one from the library (the system Photo
 * Picker — no storage permission needed). Sends it to /photo/describe and
 * hands back the extracted text, the same shape as MicButton for voice.
 */
@Composable
fun PhotoButton(model: AppModel, onText: (String) -> Unit, onError: (String) -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var menuOpen by remember { mutableStateOf(false) }
    var describing by remember { mutableStateOf(false) }
    var cameraTarget by remember { mutableStateOf<File?>(null) }

    fun describe(file: File) {
        scope.launch {
            describing = true
            try {
                val d: PhotoDescription = model.api.upload("photo/describe", file, "image/jpeg")
                val text = d.text.trim()
                if (text.isEmpty()) onError("Couldn't find anything to read in that photo.") else onText(text)
            } catch (e: Exception) {
                model.handle(e)
                onError(e.userMessage("Photo capture isn't available right now."))
            } finally {
                describing = false
                file.delete()
            }
        }
    }

    val cameraLauncher = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { captured ->
        val file = cameraTarget
        cameraTarget = null
        if (captured && file != null) describe(file) else file?.delete()
    }
    val galleryLauncher = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            describing = true
            val file = try {
                normalizeToJpeg(context, uri)
            } catch (e: Exception) {
                describing = false
                onError("Couldn't load that photo.")
                return@launch
            }
            describing = false
            if (file == null) onError("Couldn't load that photo.") else describe(file)
        }
    }

    Box {
        IconButton(
            onClick = { menuOpen = true },
            enabled = !describing,
            modifier = Modifier
                .size(44.dp)
                .background(Breno.colors.surfaceSubtle, CircleShape)
                .semantics { role = Role.Button; contentDescription = "Add a photo" },
        ) {
            if (describing) CircularProgressIndicator(Modifier.size(20.dp), color = Breno.colors.action, strokeWidth = 2.dp)
            else Icon(Icons.Filled.CameraAlt, contentDescription = null, tint = Breno.colors.textPrimary)
        }
        DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
            DropdownMenuItem(text = { Text("Take Photo") }, onClick = {
                menuOpen = false
                val file = File.createTempFile("photo-", ".jpg", context.cacheDir)
                cameraTarget = file
                try {
                    cameraLauncher.launch(FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file))
                } catch (e: android.content.ActivityNotFoundException) {
                    // No camera app on this device (some emulators, some
                    // tablets) — the Photo Picker still works.
                    cameraTarget = null
                    file.delete()
                    onError("No camera app is available on this device.")
                }
            })
            DropdownMenuItem(text = { Text("Choose Photo") }, onClick = {
                menuOpen = false
                galleryLauncher.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
            })
        }
    }
}

/**
 * The Photo Picker can hand back any image format (including HEIC); decode
 * and re-encode as JPEG so the server always sees a format it supports,
 * downscaling large photos to keep well under the upload cap. Returns null
 * if the picked item isn't a readable image.
 */
private fun normalizeToJpeg(context: Context, uri: android.net.Uri): File? {
    val bitmap = context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it) } ?: return null
    val maxDim = 2048
    val scaled = if (bitmap.width > maxDim || bitmap.height > maxDim) {
        val ratio = minOf(maxDim.toFloat() / bitmap.width, maxDim.toFloat() / bitmap.height)
        Bitmap.createScaledBitmap(bitmap, (bitmap.width * ratio).toInt(), (bitmap.height * ratio).toInt(), true)
    } else {
        bitmap
    }
    val out = File.createTempFile("photo-", ".jpg", context.cacheDir)
    FileOutputStream(out).use { scaled.compress(Bitmap.CompressFormat.JPEG, 85, it) }
    if (scaled !== bitmap) bitmap.recycle()
    scaled.recycle()
    return out
}
