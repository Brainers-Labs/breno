package ai.breno.app.core

import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Test
import java.time.LocalDateTime

/**
 * Captures go into the Knowledge library: notes (typed, voice transcripts,
 * photo descriptions) as Markdown uploads, links through documents/capture.
 * Checked against the exact wire shape. Mirrors apps/ios KnowledgeCaptureTests.
 */
class KnowledgeCaptureTest {
    private lateinit var server: MockWebServer
    private lateinit var api: ApiClient

    @Before fun setUp() {
        server = MockWebServer()
        server.start()
        api = ApiClient(server.url("/").toString(), MemoryTokenStore().apply { accessToken = "tok" })
    }

    @After fun tearDown() = server.close()

    private fun json(status: Int, body: String) = MockResponse.Builder().code(status).body(body).build()

    private val uploadAdded = """{"success":true,"data":{"id":"d1","status":"queued","job_id":"j1","duplicate":false,"metadata":{"filename":"x.md","mime_type":"text/plain","size":10,"content_hash":"h","word_count":0,"character_count":0,"page_count":0},"created_at":"2026-10-06T10:00:00.123456Z"}}"""

    @Test fun noteUploadsMarkdownToDocuments() = runTest {
        server.enqueue(json(201, uploadAdded))

        val outcome = KnowledgeCapture.save("Ahmed agreed the API deadline is October 12.", api)

        assertEquals(KnowledgeCapture.Outcome.Added, outcome)
        assertEquals("Added to your knowledge.", outcome.message)
        val req = server.takeRequest()
        assertEquals(1, server.requestCount)
        assertEquals("POST", req.method)
        assertEquals("/api/v1/documents/upload", req.url.encodedPath)
        assertEquals("Bearer tok", req.headers["Authorization"])
        assertTrue(req.headers["Content-Type"]!!.startsWith("multipart/form-data; boundary="))
        val body = req.body!!.utf8()
        assertTrue(body, body.contains("""name="file"; filename="Ahmed agreed the API deadline is October 12.md""""))
        assertTrue(body, body.contains("Content-Type: text/markdown"))
        assertTrue(body, body.contains("\r\n\r\nAhmed agreed the API deadline is October 12.\n\r\n--"))
    }

    @Test fun duplicateUploadSaysAlreadyInKnowledge() = runTest {
        server.enqueue(json(201, """{"success":true,"data":{"id":"d0","status":"completed","job_id":"","duplicate":true,"created_at":"2026-10-01T10:00:00Z"}}"""))
        val outcome = KnowledgeCapture.save("Same note again", api)
        assertEquals(KnowledgeCapture.Outcome.Duplicate, outcome)
        assertEquals("Already in your knowledge.", outcome.message)
    }

    @Test fun reprocessedUpload() = runTest {
        server.enqueue(json(201, """{"success":true,"data":{"id":"d0","status":"queued","job_id":"j2","duplicate":false,"reprocessed":true,"created_at":"2026-10-01T10:00:00Z"}}"""))
        assertEquals(KnowledgeCapture.Outcome.Reprocessed, KnowledgeCapture.save("Failed earlier", api))
    }

    @Test fun linkGoesToCapture() = runTest {
        server.enqueue(json(202, """{"success":true,"data":{"document_id":"d2","job_id":"j2","status":"queued"}}"""))

        val outcome = KnowledgeCapture.save("  https://example.com/post?id=1 \n", api)

        assertEquals(KnowledgeCapture.Outcome.LinkQueued, outcome)
        val req = server.takeRequest()
        assertEquals("/api/v1/documents/capture", req.url.encodedPath)
        assertTrue(req.headers["Content-Type"]!!.startsWith("application/json"))
        val obj = ApiClient.json.parseToJsonElement(req.body!!.utf8()).jsonObject
        assertEquals(setOf("url"), obj.keys)
        assertEquals("https://example.com/post?id=1", obj["url"]!!.jsonPrimitive.content)
    }

    @Test fun serverErrorSurfaces() = runTest {
        server.enqueue(json(400, """{"success":false,"error":{"code":"INGESTION_FAILED","message":"validation error"}}"""))
        try {
            KnowledgeCapture.save("Something", api)
            fail("expected an error")
        } catch (e: ApiException.Server) {
            assertEquals(400, e.status)
            assertEquals("INGESTION_FAILED", e.code)
        }
    }

    @Test fun linkDetection() {
        assertEquals("https://example.com", KnowledgeCapture.link("https://example.com"))
        assertEquals("http://example.com/a", KnowledgeCapture.link(" http://example.com/a "))
        assertNull(KnowledgeCapture.link("Read https://example.com later"))
        assertNull(KnowledgeCapture.link("example.com"))
        assertNull(KnowledgeCapture.link("ftp://example.com/file"))
        assertNull(KnowledgeCapture.link(""))
    }

    @Test fun noteFilenamePassesServerValidator() {
        // Mirrors apps/api validators: ^[a-zA-Z0-9_\-. ]+$, no "..", ".md" extension.
        val allowed = Regex("""^[a-zA-Z0-9_\-. ]+$""")
        val now = LocalDateTime.of(2026, 10, 6, 14, 30)
        val cases = listOf(
            "Ahmed's plan: ship v2.0 / 3.0 on Oct 12!",
            "# Heading\nbody",
            "\n\n   \nSecond line wins",
            "مرحبا بالعالم",
            "word ".repeat(40),
            "..",
        )
        for (input in cases) {
            val name = KnowledgeCapture.noteFilename(input, now)
            assertTrue(name, name.endsWith(".md"))
            assertFalse(name, name.dropLast(3).contains('.'))
            assertTrue(name, name.length <= 63)
            assertTrue(name, allowed.matches(name))
        }
        assertEquals("Ahmeds plan ship v2 0 3 0 on Oct 12.md", KnowledgeCapture.noteFilename("Ahmed's plan: ship v2.0 / 3.0 on Oct 12!", now))
        assertEquals("Heading.md", KnowledgeCapture.noteFilename("# Heading\nbody", now))
        assertEquals("Second line wins.md", KnowledgeCapture.noteFilename("\n\n   \nSecond line wins", now))
        assertEquals("Note 2026-10-06 1430.md", KnowledgeCapture.noteFilename("مرحبا", now))
    }

    @Test fun noteBodyIsDeterministicAndSniffable() {
        assertArrayEquals(KnowledgeCapture.noteBody("hello"), KnowledgeCapture.noteBody("  hello  "))
        assertEquals("hello\n", KnowledgeCapture.noteBody("hello").decodeToString())
        assertTrue(KnowledgeCapture.noteBody("ok").size >= 4)
    }
}
