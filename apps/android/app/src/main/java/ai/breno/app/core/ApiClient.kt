package ai.breno.app.core

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNamingStrategy
import kotlinx.serialization.serializer
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.asRequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit

sealed class ApiException(message: String, cause: Throwable? = null) : Exception(message, cause) {
    /** The session is gone (expired, revoked, or the member was removed). */
    class Unauthorized : ApiException("Your session has ended. Please sign in again.")

    /** The server answered with an error envelope. */
    class Server(val status: Int, val code: String?, message: String) : ApiException(message)

    class Transport(cause: Throwable? = null) : ApiException("Can't reach Breno. Check your connection and try again.", cause)

    class Decoding(val detail: String) : ApiException("Breno sent a response this version of the app doesn't understand.")
}

/** Where access and refresh tokens live between launches. */
interface TokenStore {
    var accessToken: String?
    var refreshToken: String?
}

class MemoryTokenStore : TokenStore {
    override var accessToken: String? = null
    override var refreshToken: String? = null
}

/**
 * Talks to the Breno API (/api/v1). Holds the tokens, refreshes the access
 * token once on a 401, and persists tokens through [TokenStore].
 */
class ApiClient(
    baseUrl: String,
    private val tokens: TokenStore,
    private val http: OkHttpClient = defaultHttp(),
) {
    @Volatile var baseUrl: String = baseUrl
        private set

    private val refreshLock = Mutex()

    val hasSession: Boolean get() = tokens.accessToken != null

    fun setBaseUrl(url: String) { baseUrl = url }

    fun store(session: Session) {
        tokens.accessToken = session.accessToken
        session.refreshToken?.let { tokens.refreshToken = it }
    }

    fun clear() {
        tokens.accessToken = null
        tokens.refreshToken = null
    }

    suspend inline fun <reified T> get(path: String): T = send(path, "GET", null, serializer())

    suspend inline fun <reified B, reified T> post(path: String, body: B): T =
        send(path, "POST", json.encodeToString(serializer<B>(), body).toRequestBody(JSON), serializer())

    suspend inline fun <reified T> post(path: String): T = send(path, "POST", "{}".toRequestBody(JSON), serializer())

    suspend inline fun <reified T> delete(path: String): T = send(path, "DELETE", null, serializer())

    suspend inline fun <reified B, reified T> patch(path: String, body: B): T =
        send(path, "PATCH", json.encodeToString(serializer<B>(), body).toRequestBody(JSON), serializer())

    /**
     * Consumes `GET search/ask/stream` (SSE): `onChunk` fires for each
     * generation token, then this resolves with the same trust-gated
     * [Answer] the blocking `POST search/ask` returns, produced after the
     * grounding audit on the server — exactly like the blocking path, just
     * with the text arriving incrementally. Throws on anything short of a
     * clean `done` event — no auth retry, unlike [send], since the caller
     * falls back to the blocking POST on any failure, which goes through the
     * normal 401-refresh path.
     */
    suspend fun askStream(question: String, conversationId: String?, onChunk: (String) -> Unit): Answer =
        withContext(Dispatchers.IO) {
            val url = endpoint(baseUrl, "search/ask/stream").newBuilder()
                .addQueryParameter("question", question)
                .apply { conversationId?.let { addQueryParameter("conversation_id", it) } }
                .build()
            val reqBuilder = Request.Builder().url(url).header("Accept", "text/event-stream")
            tokens.accessToken?.let { reqBuilder.header("Authorization", "Bearer $it") }

            try {
                http.newCall(reqBuilder.build()).execute().use { resp ->
                    if (!resp.isSuccessful || resp.header("Content-Type")?.contains("text/event-stream") != true) {
                        throw ApiException.Transport()
                    }
                    val source = resp.body.source()
                    var eventName = "message"
                    var final: Answer? = null
                    var streamFailed = false
                    while (true) {
                        val line = source.readUtf8Line() ?: break
                        if (line.isEmpty()) {
                            eventName = "message"
                            continue
                        }
                        when {
                            line.startsWith("event: ") -> eventName = line.removePrefix("event: ")
                            line.startsWith("data: ") -> {
                                val data = line.removePrefix("data: ")
                                when (eventName) {
                                    "chunk" -> runCatching { json.decodeFromString(ChunkEvent.serializer(), data) }.getOrNull()?.let { onChunk(it.text) }
                                    "done" -> final = runCatching { json.decodeFromString(Answer.serializer(), data) }.getOrNull()
                                    "error" -> streamFailed = true
                                }
                            }
                        }
                    }
                    final?.takeIf { !streamFailed } ?: throw ApiException.Transport()
                }
            } catch (e: IOException) {
                throw ApiException.Transport(e)
            }
        }

    @kotlinx.serialization.Serializable
    private data class ChunkEvent(val text: String)

    suspend inline fun <reified T> upload(path: String, file: File, mimeType: String): T {
        val body = MultipartBody.Builder().setType(MultipartBody.FORM)
            .addFormDataPart("file", file.name, file.asRequestBody(mimeType.toMediaType()))
            .build()
        return send(path, "POST", body, serializer())
    }

    /** Multipart upload of in-memory bytes as the form field "file". */
    suspend inline fun <reified T> upload(path: String, bytes: ByteArray, filename: String, mimeType: String): T {
        val body = MultipartBody.Builder().setType(MultipartBody.FORM)
            .addFormDataPart("file", filename, bytes.toRequestBody(mimeType.toMediaType()))
            .build()
        return send(path, "POST", body, serializer())
    }

    suspend fun <T> send(path: String, method: String, body: RequestBody?, serializer: KSerializer<T>, retried: Boolean = false): T {
        val sentWith = tokens.accessToken
        val (status, text) = execute(endpoint(baseUrl, path), method, body, sentWith)
        if (status == 401 && !path.startsWith("auth/")) {
            if (!retried && refresh(sentWith)) return send(path, method, body, serializer, retried = true)
            clear()
            throw ApiException.Unauthorized()
        }
        return decodeEnvelope(text, status, serializer)
    }

    private suspend fun execute(url: HttpUrl, method: String, body: RequestBody?, token: String?): Pair<Int, String> =
        withContext(Dispatchers.IO) {
            val req = Request.Builder().url(url).method(method, body).header("Accept", "application/json")
            token?.let { req.header("Authorization", "Bearer $it") }
            try {
                http.newCall(req.build()).execute().use { it.code to it.body.string() }
            } catch (e: IOException) {
                throw ApiException.Transport(e)
            }
        }

    /**
     * Rotates the tokens with the refresh token. Concurrent 401s share one
     * refresh: a caller whose token was already replaced just retries.
     */
    private suspend fun refresh(rejected: String?): Boolean = refreshLock.withLock {
        if (tokens.accessToken != null && tokens.accessToken != rejected) return true
        val refreshToken = tokens.refreshToken ?: return false
        val payload = json.encodeToString(RefreshRequest.serializer(), RefreshRequest(refreshToken)).toRequestBody(JSON)
        val (status, text) = runCatching { execute(endpoint(baseUrl, "auth/refresh"), "POST", payload, null) }.getOrNull() ?: return false
        if (status != 200) return false
        val session = runCatching { decodeEnvelope(text, status, Session.serializer()) }.getOrNull() ?: return false
        store(session)
        true
    }

    @kotlinx.serialization.Serializable
    private data class RefreshRequest(val refreshToken: String)

    companion object {
        val JSON = "application/json".toMediaType()

        val json = Json {
            ignoreUnknownKeys = true
            explicitNulls = false
            encodeDefaults = true
            namingStrategy = JsonNamingStrategy.SnakeCase
        }

        fun defaultHttp(): OkHttpClient = OkHttpClient.Builder()
            .callTimeout(90, TimeUnit.SECONDS)
            .readTimeout(90, TimeUnit.SECONDS)
            .build()

        /** Resolves "commitments/due?horizon=24h" against "<base>/api/v1/", keeping the query. */
        fun endpoint(base: String, path: String): HttpUrl {
            val root = if (base.endsWith("/")) base else "$base/"
            return root.toHttpUrl().resolve("api/v1/$path") ?: throw ApiException.Transport()
        }

        fun <T> decodeEnvelope(text: String, status: Int, serializer: KSerializer<T>): T {
            val ok = status in 200..299
            val envelope = try {
                json.decodeFromString(Envelope.serializer(serializer), text)
            } catch (e: Exception) {
                if (!ok) throw ApiException.Server(status, null, "Something went wrong ($status).")
                throw ApiException.Decoding(e.message ?: e.toString())
            }
            val value = envelope.data
            if (!ok || !envelope.success || value == null) {
                throw ApiException.Server(status, envelope.error?.code, envelope.error?.message ?: "Something went wrong ($status).")
            }
            return value
        }
    }
}

/** For endpoints whose response body the app doesn't need. */
typealias Ignored = JsonElement
