package ai.breno.app.core

import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import java.util.Locale

/**
 * Turns a mobile capture (typed text, a voice transcript, a photo's
 * description, or a link) into a knowledge item, so it shows up in the
 * Knowledge library next to everything else the workspace keeps.
 *
 * - A lone http(s) link goes to `POST documents/capture`, where Breno fetches
 *   and reads the page.
 * - Anything else is uploaded as a Markdown note to `POST documents/upload`.
 *   The body is exactly the captured text, so capturing the same note twice
 *   is caught by the server's content-hash dedupe. Mirrors the iOS
 *   KnowledgeCapture.
 */
object KnowledgeCapture {
    enum class Outcome(val message: String) {
        Added("Added to your knowledge."),
        LinkQueued("Link saved — Breno is reading it now."),
        Duplicate("Already in your knowledge."),
        Reprocessed("Already in your knowledge — Breno is processing it again."),
    }

    /** The link to capture when the whole text is a single http(s) URL. */
    fun link(text: String): String? {
        val trimmed = text.trim()
        if (trimmed.isEmpty() || trimmed.any { it.isWhitespace() }) return null
        if (!trimmed.startsWith("http://", ignoreCase = true) && !trimmed.startsWith("https://", ignoreCase = true)) return null
        val url = trimmed.toHttpUrlOrNull() ?: return null
        return if (url.host.isNotEmpty()) trimmed else null
    }

    private val fallbackFormat = DateTimeFormatter.ofPattern("yyyy-MM-dd HHmm", Locale.US)

    /**
     * A filename the upload validator accepts (letters, digits, space, "-",
     * "_" and one ".md"); the server turns it into the item's title. Taken
     * from the note's first line, else "Note <date> <time>".
     */
    fun noteFilename(text: String, now: LocalDateTime = LocalDateTime.now()): String {
        val firstLine = text.lineSequence().map { it.trim() }.firstOrNull { it.isNotEmpty() }.orEmpty()
        val cleaned = buildString {
            for (ch in firstLine.trimStart('#')) {
                if (ch == '\'' || ch == '’') continue // "Ahmed's" → "Ahmeds", not "Ahmed s"
                val keep = ch.code < 128 && (ch.isLetterOrDigit() || ch == '-' || ch == '_')
                append(if (keep) ch else ' ')
            }
        }
        var title = cleaned.split(' ').filter { it.isNotEmpty() }.joinToString(" ")
        if (title.length > 60) {
            title = title.take(60)
            val space = title.lastIndexOf(' ')
            if (space > 0) title = title.substring(0, space)
        }
        title = title.trim(' ', '-', '_')
        if (title.isEmpty()) title = "Note ${now.format(fallbackFormat)}"
        return "$title.md"
    }

    /** The note's bytes: the text itself (no timestamp, so dedupe works), padded to the 4 bytes the server needs to sniff a file type. */
    fun noteBody(text: String): ByteArray {
        var body = text.trim() + "\n"
        while (body.toByteArray().size < 4) body += "\n"
        return body.toByteArray()
    }

    suspend fun save(text: String, api: ApiClient, now: LocalDateTime = LocalDateTime.now()): Outcome {
        link(text)?.let { url ->
            val r: LinkCaptureResult = api.post("documents/capture", LinkCaptureRequest(url))
            return if (r.duplicate) Outcome.Duplicate else Outcome.LinkQueued
        }
        val r: UploadResult = api.upload("documents/upload", noteBody(text), noteFilename(text, now), "text/markdown")
        return when {
            r.reprocessed -> Outcome.Reprocessed
            r.duplicate -> Outcome.Duplicate
            else -> Outcome.Added
        }
    }
}
