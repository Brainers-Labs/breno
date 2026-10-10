package ai.breno.app.ui

import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.testTag
import androidx.core.content.ContextCompat
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import ai.breno.app.core.AppModel
import ai.breno.app.core.userMessage
import kotlinx.coroutines.launch
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

@Composable
fun SignInScreen(model: AppModel) {
    var email by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var server by rememberSaveable { mutableStateOf(model.configuredBaseUrl()) }
    var showServer by rememberSaveable { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val focus = LocalFocusManager.current
    var submitAfterPermission by remember { mutableStateOf(false) }
    val localNetwork = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) submitAfterPermission = true
        else error = "Allow access to devices on your local network to reach this server."
    }

    fun submit() {
        val url = server.trim()
        val parsed = url.toHttpUrlOrNull()
        if (parsed == null) {
            error = "Enter a valid server address."
            return
        }
        if (Build.VERSION.SDK_INT >= 37 && isPrivateNetworkHost(parsed.host) &&
            ContextCompat.checkSelfPermission(context, LOCAL_NETWORK) != PackageManager.PERMISSION_GRANTED
        ) {
            localNetwork.launch(LOCAL_NETWORK)
            return
        }
        focus.clearFocus()
        busy = true
        error = null
        scope.launch {
            try {
                model.signIn(email.trim().lowercase(), password, url)
            } catch (e: Exception) {
                model.handle(e)
                error = e.userMessage("Sign-in failed.")
            } finally {
                busy = false
            }
        }
    }

    LaunchedEffect(submitAfterPermission) {
        if (submitAfterPermission) {
            submitAfterPermission = false
            submit()
        }
    }

    Column(
        Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(24.dp),
    ) {
        Column(Modifier.padding(top = 48.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("Breno", style = MaterialTheme.typography.displaySmall, fontWeight = FontWeight.Bold, color = Breno.colors.textPrimary)
            Text("Intelligence that stays with you.", color = Breno.colors.textSecondary)
        }

        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            OutlinedTextField(
                value = email, onValueChange = { email = it },
                label = { Text("Email") }, singleLine = true, shape = FieldShape, colors = fieldColors(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email, imeAction = ImeAction.Next, autoCorrectEnabled = false),
                modifier = Modifier.fillMaxWidth().testTag("signin.email").semantics { contentType = ContentType.Username },
            )
            OutlinedTextField(
                value = password, onValueChange = { password = it },
                label = { Text("Password") }, singleLine = true, shape = FieldShape, colors = fieldColors(),
                visualTransformation = PasswordVisualTransformation(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Go),
                keyboardActions = KeyboardActions(onGo = { if (email.isNotBlank() && password.isNotEmpty()) submit() }),
                modifier = Modifier.fillMaxWidth().testTag("signin.password").semantics { contentType = ContentType.Password },
            )
        }

        error?.let { Text(it, color = Breno.colors.danger, style = MaterialTheme.typography.bodySmall) }

        PrimaryButton("Sign in", onClick = ::submit, enabled = email.isNotBlank() && password.isNotEmpty(), busy = busy, modifier = Modifier.testTag("signin.submit"))

        Column {
            TextButton(onClick = { showServer = !showServer }) {
                Text(if (showServer) "Server ▴" else "Server ▾", color = Breno.colors.textSecondary)
            }
            AnimatedVisibility(showServer) {
                OutlinedTextField(
                    value = server, onValueChange = { server = it },
                    placeholder = { Text("https://api.example.com") }, singleLine = true, shape = FieldShape, colors = fieldColors(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, autoCorrectEnabled = false),
                    modifier = Modifier.fillMaxWidth().testTag("signin.server"),
                )
            }
        }

        Text(
            "New to Breno? Create your account on the web — your workspace starts free on the Solo plan.",
            style = MaterialTheme.typography.bodySmall, color = Breno.colors.textSecondary,
        )
    }
}

private const val LOCAL_NETWORK = "android.permission.ACCESS_LOCAL_NETWORK"

/**
 * Private IPv4 ranges and mDNS names: on Android 17+ reaching these needs the
 * local-network permission. Loopback and public hosts don't.
 */
internal fun isPrivateNetworkHost(host: String): Boolean {
    if (host.endsWith(".local")) return true
    val octets = host.split('.').mapNotNull { it.toIntOrNull() }
    if (octets.size != 4) return false
    val (a, b) = octets
    return a == 10 || (a == 172 && b in 16..31) || (a == 192 && b == 168) || (a == 169 && b == 254)
}
