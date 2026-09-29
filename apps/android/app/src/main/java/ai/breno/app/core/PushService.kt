package ai.breno.app.core

import android.content.Context
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.serialization.Serializable

@Serializable
internal data class DeviceRegisterRequest(val platform: String = "android", val token: String)

/**
 * Registers this device's FCM token for push (approvals, routine failures).
 * Built independently of AppModel/its ViewModel scope — FCM can invoke
 * [onNewToken] in a freshly-spun-up process with no Activity alive, so this
 * reads the same persisted session ([SecureTokenStore]) and server URL
 * directly rather than depending on a live AppModel instance.
 */
class PushService : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        val context: Context = applicationContext
        val api = ApiClient(configuredBaseUrl(context), SecureTokenStore(context))
        CoroutineScope(Dispatchers.IO).launch {
            if (!api.hasSession) return@launch
            runCatching { api.post<DeviceRegisterRequest, Ignored>("devices", DeviceRegisterRequest(token = token)) }
        }
    }
}

private fun configuredBaseUrl(context: Context): String =
    context.getSharedPreferences("breno.settings", Context.MODE_PRIVATE).getString(AppModel.SERVER_KEY, null)
        ?: ai.breno.app.BuildConfig.DEFAULT_API_BASE_URL

/** The token FCM already has for this install, or null if push isn't configured / it fails. */
private suspend fun currentFcmToken(): String? = suspendCancellableCoroutine { cont ->
    FirebaseMessaging.getInstance().token
        .addOnSuccessListener { cont.resumeWith(Result.success(it)) }
        .addOnFailureListener { cont.resumeWith(Result.success(null)) }
}

/**
 * Registers whatever FCM token this install already has, right after sign-in
 * — [PushService.onNewToken] alone only fires on a *new* token (first
 * install or rotation), not on every sign-in, so a token obtained before
 * this account signed in would otherwise never reach the server. Returns the
 * registered token (so the caller can unregister it on sign-out) or null —
 * without BuildConfig.FIREBASE_CONFIGURED (no google-services.json), or on
 * any failure along the way, since push is a delivery channel on top of the
 * in-app inbox, never something sign-in should fail over.
 */
suspend fun registerCurrentPushToken(api: ApiClient): String? {
    if (!ai.breno.app.BuildConfig.FIREBASE_CONFIGURED) return null
    val token = runCatching { currentFcmToken() }.getOrNull() ?: return null
    val ok = runCatching { api.post<DeviceRegisterRequest, Ignored>("devices", DeviceRegisterRequest(token = token)) }.isSuccess
    return token.takeIf { ok }
}
