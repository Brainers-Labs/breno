package ai.breno.app.core

import android.app.Application
import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import ai.breno.app.BuildConfig
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

/**
 * App-wide state: who is signed in, which workspace is active, and the API
 * client every screen uses.
 */
class AppModel(app: Application) : AndroidViewModel(app) {
    enum class Phase { Launching, SignedOut, SignedIn }

    private val settings = app.getSharedPreferences("breno.settings", Context.MODE_PRIVATE)

    val api = ApiClient(configuredBaseUrl(), SecureTokenStore(app))

    var phase by mutableStateOf(Phase.Launching)
        private set
    var profile by mutableStateOf<Profile?>(null)
        private set
    var workspaces by mutableStateOf<List<WorkspaceSummary>>(emptyList())
        private set

    /** Bumped whenever the workspace changes so screens reload their data. */
    var workspaceEpoch by mutableIntStateOf(0)
        private set
    private var registeredPushToken: String? = null

    val activeWorkspace: WorkspaceSummary? get() = workspaces.firstOrNull { it.isActive } ?: workspaces.firstOrNull()
    val role: String get() = activeWorkspace?.role ?: profile?.role ?: "member"
    val isReadOnly: Boolean get() = role == "viewer"

    init {
        viewModelScope.launch { start() }
    }

    /** The server the person picked on the sign-in screen, else the build default. */
    fun configuredBaseUrl(): String = settings.getString(SERVER_KEY, null) ?: BuildConfig.DEFAULT_API_BASE_URL

    private suspend fun start() {
        if (!api.hasSession) {
            phase = Phase.SignedOut
            return
        }
        phase = try {
            loadIdentity()
            registeredPushToken = registerCurrentPushToken(api)
            Phase.SignedIn
        } catch (e: Exception) {
            // No usable session (or no network on a cold start with an expired
            // token) — ask the person to sign in rather than showing stale or
            // made-up content.
            Phase.SignedOut
        }
    }

    @Serializable
    private data class Credentials(val email: String, val password: String)

    suspend fun signIn(email: String, password: String, server: String) {
        settings.edit().putString(SERVER_KEY, server).apply()
        api.setBaseUrl(server)
        val session: Session = api.post("auth/login", Credentials(email, password))
        api.store(session)
        loadIdentity()
        registeredPushToken = registerCurrentPushToken(api)
        phase = Phase.SignedIn
    }

    fun signOut() {
        viewModelScope.launch {
            registeredPushToken?.let { token -> runCatching { api.delete<Ignored>("devices/$token") } }
            runCatching { api.post<Ignored>("auth/logout") }
            api.clear()
            profile = null
            workspaces = emptyList()
            registeredPushToken = null
            phase = Phase.SignedOut
        }
    }

    @Serializable
    private data class Switch(val orgId: String)

    suspend fun switchWorkspace(id: String) {
        val session: Session = api.post("auth/switch-org", Switch(id))
        api.store(session)
        loadIdentity()
        workspaceEpoch++
    }

    /** Call when any request fails; signs out if the session ended. */
    fun handle(error: Throwable) {
        if (error is ApiException.Transport) android.util.Log.w("Breno", "request failed", error.cause)
        if (error is ApiException.Unauthorized) {
            profile = null
            workspaces = emptyList()
            phase = Phase.SignedOut
        }
    }

    private suspend fun loadIdentity() = coroutineScope {
        val me = async { api.get<Profile>("me") }
        val list = async { runCatching { api.get<WorkspaceList>("organizations/") }.getOrNull() }
        profile = me.await()
        workspaces = list.await()?.organizations.orEmpty()
    }

    companion object {
        const val SERVER_KEY = "breno.api.baseURL"
    }
}

/** The message to show a person for a failed request. */
fun Throwable.userMessage(fallback: String): String = (this as? ApiException)?.message ?: fallback
