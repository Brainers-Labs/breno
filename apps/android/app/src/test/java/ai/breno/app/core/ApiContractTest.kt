package ai.breno.app.core

import kotlinx.coroutines.test.runTest
import kotlinx.serialization.builtins.ListSerializer
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Test

/**
 * Decodes payloads shaped exactly like the Go API's JSON (see
 * docs/openapi.yaml and the Go structs' json tags) so contract drift shows up
 * here rather than as a blank screen. Mirrors apps/ios/BrenoTests.
 */
class ApiContractTest {
    private inline fun <reified T> decode(json: String, status: Int = 200): T =
        ApiClient.decodeEnvelope(json, status, kotlinx.serialization.serializer<T>())

    @Test fun loginSession() {
        val s: Session = decode("""{"success":true,"data":{"access_token":"a","refresh_token":"r","user_id":"u","org_id":"o","role":"owner","plan":"solo","onboarding_completed":true,"card_tour_completed":false,"email_verified":true}}""")
        assertEquals("a", s.accessToken)
        assertEquals("owner", s.role)
        assertEquals("solo", s.plan)
    }

    @Test fun workspaceList() {
        val list: WorkspaceList = decode("""{"success":true,"data":{"organizations":[{"org_id":"1","name":"Maya's workspace","plan":"solo","member_count":1,"role":"owner","is_active":true},{"org_id":"2","name":"Acme","plan":"team","member_count":12,"role":"member","is_active":false}]}}""")
        assertEquals(2, list.organizations.size)
        assertEquals("Just you", list.organizations[0].sizeLabel)
        assertEquals("12 people", list.organizations[1].sizeLabel)
        assertTrue(list.organizations[0].isActive)
    }

    @Test fun briefingWithNanosecondDates() {
        val b: Briefing = decode("""{"success":true,"data":{"date":"2026-09-25","greeting":"Good morning","executive_summary":"Two things today.","schedule":[{"id":"e1","title":"Product sync","start_time":"2026-09-25T10:00:00.123456789Z","end_time":"2026-09-25T11:00:00Z","attendees":[]}],"obligations":[{"id":"c1","text":"Send the proposal","overdue":false}],"recent_decisions":["Ship on Oct 12"],"active_focus":[],"generated_at":"2026-09-25T06:00:00.5+01:00"}}""")
        assertEquals("Product sync", b.schedule?.first()?.title)
        assertEquals(10, b.schedule?.first()?.start?.hour)
        assertEquals("Two things today.", b.executiveSummary)
        assertEquals("Send the proposal", b.obligations?.first()?.text)
        assertEquals(listOf("Ship on Oct 12"), b.recentDecisions)
    }

    @Test fun photoDescription() {
        val d: PhotoDescription = decode("""{"success":true,"data":{"text":"Order #1042, $120.00, Paid"}}""")
        assertEquals("Order #1042, $120.00, Paid", d.text)
    }

    @Test fun commitmentDecoding() {
        // The Go API tags these plain camelCase, not snake_case — including
        // "artifactID" (capital ID). @SerialName is not enough here: the
        // SnakeCase naming strategy transforms @SerialName values too (it
        // does not exempt them), so this pins the @JsonNames fix instead,
        // which is used as a literal decode key regardless of the strategy.
        val list: List<Commitment> = ApiClient.decodeEnvelope(
            """{"success":true,"data":[{"id":"c1","text":"Send the deck","dueAt":"2026-10-01T09:00:00Z","status":"pending","artifactID":"doc1","artifactTitle":"Q4 Deck"}]}""",
            200, ListSerializer(Commitment.serializer()),
        )
        val c = list.single()
        assertEquals("Send the deck", c.text)
        assertEquals("pending", c.status)
        assertEquals("doc1", c.artifactId)
        assertEquals("Q4 Deck", c.artifactTitle)
        assertEquals(2026, c.due?.year)
    }

    @Test fun updateCommitmentRequestOmitsUnsetFields() {
        // explicitNulls = false must drop "due" here, or a bare mark-done
        // PATCH would look like a snooze to the server's own null check.
        assertEquals("""{"status":"done"}""", ApiClient.json.encodeToString(UpdateCommitmentRequest.serializer(), UpdateCommitmentRequest(status = "done")))
        assertEquals(
            """{"due":"2026-10-05T09:00:00Z"}""",
            ApiClient.json.encodeToString(UpdateCommitmentRequest.serializer(), UpdateCommitmentRequest(due = "2026-10-05T09:00:00Z")),
        )
    }

    @Test fun answerWithEvidence() {
        val a: Answer = decode("""{"success":true,"data":{"answer":"October 12.","confidence":0.82,"search_mode":"hybrid","prompt_version":"v","model_version":"m","retrieval_version":"r","processing_time_ms":12,"evidence":[{"chunk_id":"c1","document_id":"d1","text":"Ahmed agreed…","method":"semantic","semantic_score":0.9,"keyword_score":0,"graph_score":0,"freshness_score":1,"confidence_score":0.8,"final_score":0.85}],"history_id":"h1","suggestions":[]}}""")
        assertEquals("October 12.", a.answer)
        assertEquals("d1", a.evidence?.first()?.documentId)
    }

    @Test fun approvalsInbox() {
        val items: List<ApprovalItem> = ApiClient.decodeEnvelope(
            """{"success":true,"data":[{"id":"ap1","org_id":"o","subject_type":"action","subject_id":"a1","title":"Slack · post","risk":"medium","requested_by":"u1","requested_by_kind":"agent","agent_definition_id":"d1","agent_version":2,"reason":"Friday update","payload":{"text":"Weekly summary","channel":"#team","count":3},"evidence":[],"approver_roles":["owner","admin"],"requester_may_approve":true,"policy_decision":{"outcome":"approve"},"status":"pending","expires_at":"2026-09-26T09:00:00.123456Z","decision_note":"","created_at":"2026-09-25T09:00:00Z","updated_at":"2026-09-25T09:00:00Z","expired":false,"can_decide":true}]}""",
            200, ListSerializer(ApprovalItem.serializer()),
        )
        val a = items.single()
        assertEquals("Agent · v2", a.requesterLabel("someone-else"))
        assertEquals(listOf("channel" to "#team", "count" to "3", "text" to "Weekly summary"), a.fields)
        assertTrue(a.canDecide)
        assertEquals("The requester or workspace owners or admins can decide this.", a.whoCanDecide)
        assertEquals(9, parseApiDate(a.expiresAt)?.hour)
    }

    @Test fun decisionReportsWhatDidNotHappen() {
        val r: DecisionResult = decode("""{"success":true,"data":{"approval":{"id":"ap1","status":"approved"},"subject_error":"Slack isn't connected for this workspace, so nothing was sent"}}""")
        assertEquals("Slack isn't connected for this workspace, so nothing was sent", r.subjectError)
    }

    @Test fun decisionNoteEncoding() {
        assertEquals("""{"note":"ship it"}""", ApiClient.json.encodeToString(DecisionNote.serializer(), DecisionNote("ship it")))
    }

    @Test fun answerContextPacket() {
        val a: Answer = decode("""{"success":true,"data":{"answer":"Policy A in March.","confidence":0.7,"evidence":[],"history_id":"h","context":{"intent":{"kind":"as_of","as_of":"2026-03-31T23:59:59.999999999Z","terms":["pricing"]},"facts":[{"id":"f1","key":"policy:pricing","text":"Pricing Policy A","status":"Superseded","valid_from":"2026-01-01T00:00:00Z","valid_until":"2026-07-01T00:00:00Z","observed_at":"2026-09-25T10:00:00.123Z","verification":"unverified","confidence":1,"private":false,"kind":"fact"},{"id":"q1","key":"qa:1","text":"Previously asked","status":"Observed","valid_from":"2026-09-01T00:00:00Z","observed_at":"2026-09-01T00:00:00Z","verification":"unverified","confidence":1,"private":true,"kind":"previous_answer"}],"later_versions":[{"id":"f2","key":"policy:pricing","text":"Pricing Policy B","status":"Observed","valid_from":"2026-07-01T00:00:00Z","observed_at":"2026-09-25T10:00:00Z","verification":"unverified","confidence":1,"private":false,"kind":"fact"}],"decisions":[{"id":"d1","name":"Move discount to 20%","rationale":"Churn","decided_at":"2026-06-20T00:00:00Z","status":"active","source_type":"meeting"}]}}}""")
        val c = a.context!!
        assertEquals("as_of", c.intent.kind)
        assertEquals(listOf("Pricing Policy A"), c.shownFacts.map { it.text })
        assertEquals("Pricing Policy B", c.laterVersions?.first()?.text)
        assertEquals("meeting", c.decisions?.first()?.sourceType)
        assertEquals(false, c.isEmpty)
        assertEquals(7, parseApiDate(c.shownFacts.first().validUntil!!)?.monthValue)
    }

    @Test fun errorEnvelopeSurfacesServerMessage() {
        try {
            decode<Session>("""{"success":false,"error":{"code":"READ_ONLY_ROLE","message":"Viewers can't make changes in this workspace"}}""", status = 403)
            fail("expected an error")
        } catch (e: ApiException.Server) {
            assertEquals(403, e.status)
            assertEquals("READ_ONLY_ROLE", e.code)
            assertEquals("Viewers can't make changes in this workspace", e.message)
        }
    }

    @Test fun nonJsonErrorBodyStillReportsStatus() {
        try {
            decode<Session>("<html>bad gateway</html>", status = 502)
            fail("expected an error")
        } catch (e: ApiException.Server) {
            assertEquals(502, e.status)
        }
    }

    @Test fun endpointKeepsQueryAndBasePath() {
        assertEquals("http://localhost:8080/api/v1/commitments/due?horizon=24h", ApiClient.endpoint("http://localhost:8080", "commitments/due?horizon=24h").toString())
        assertEquals("https://example.com/breno/api/v1/me", ApiClient.endpoint("https://example.com/breno/", "me").toString())
        assertEquals("https://example.com/breno/api/v1/me", ApiClient.endpoint("https://example.com/breno", "me").toString())
    }

    @Test fun uploadResultFlagsDuplicate() {
        val r: UploadResult = decode("""{"success":true,"data":{"id":"d0","status":"completed","job_id":"","duplicate":true,"metadata":{"filename":"n.md","mime_type":"text/plain","size":5,"content_hash":"h","word_count":0,"character_count":0,"page_count":0},"created_at":"2026-10-01T10:00:00Z"}}""")
        assertEquals("d0", r.id)
        assertTrue(r.duplicate)
        assertEquals(false, r.reprocessed)
    }

    @Test fun linkCaptureResult() {
        val r: LinkCaptureResult = decode("""{"success":true,"data":{"document_id":"d2","job_id":"j2","status":"queued"}}""")
        assertEquals("d2", r.documentId)
        assertEquals("j2", r.jobId)
    }

    @Test fun linkCaptureRequestEncoding() {
        assertEquals("""{"url":"https://example.com"}""", ApiClient.json.encodeToString(LinkCaptureRequest.serializer(), LinkCaptureRequest("https://example.com")))
    }

    @Test fun documentListDecodes() {
        val docs: List<DocumentSummary> = ApiClient.decodeEnvelope(
            """{"success":true,"data":[{"id":"d1","org_id":"o","title":"Q4 plan","status":"completed","content_hash":"h","created_at":"2026-10-06T10:00:00.123456789Z","updated_at":"2026-10-06T10:00:00Z","tags":null,"content_editable":false},{"id":"d2","org_id":"o","title":"Voice note","status":"queued","content_hash":"h2","created_at":"2026-10-06T11:00:00Z","updated_at":"2026-10-06T11:00:00Z","tags":[],"content_editable":true}],"meta":{"limit":5,"offset":0,"count":2}}""",
            200, ListSerializer(DocumentSummary.serializer()),
        )
        assertEquals(listOf("Q4 plan", "Voice note"), docs.map { it.title })
        assertTrue(docs[0].isReady)
        assertEquals(false, docs[1].isReady)
        assertEquals(10, docs[0].created?.hour)
    }

    @Test fun askRequestUsesSnakeCase() {
        val raw = ApiClient.json.encodeToString(AskRequest.serializer(), AskRequest("q", "c1"))
        assertEquals("""{"question":"q","conversation_id":"c1"}""", raw)
    }
}

/** The client against a real HTTP server: auth header, refresh-once, sign-out. */
class ApiClientHttpTest {
    private lateinit var server: MockWebServer
    private lateinit var tokens: MemoryTokenStore
    private lateinit var api: ApiClient

    @Before fun setUp() {
        server = MockWebServer()
        server.start()
        tokens = MemoryTokenStore().apply { accessToken = "old"; refreshToken = "r1" }
        api = ApiClient(server.url("/").toString(), tokens)
    }

    @After fun tearDown() = server.close()

    private fun json(status: Int, body: String) = MockResponse.Builder().code(status).body(body).build()

    @Test fun refreshesOnceThenRetries() = runTest {
        server.enqueue(json(401, """{"success":false,"error":{"code":"UNAUTHORIZED","message":"expired"}}"""))
        server.enqueue(json(200, """{"success":true,"data":{"access_token":"new","refresh_token":"r2"}}"""))
        server.enqueue(json(200, """{"success":true,"data":{"id":"u","email":"maya@example.com","name":"Maya","role":"owner"}}"""))

        val me: Profile = api.get("me")

        assertEquals("Maya", me.name)
        assertEquals("Bearer old", server.takeRequest().headers["Authorization"])
        val refresh = server.takeRequest()
        assertEquals("/api/v1/auth/refresh", refresh.url.encodedPath)
        assertEquals("""{"refresh_token":"r1"}""", refresh.body?.utf8())
        assertEquals("Bearer new", server.takeRequest().headers["Authorization"])
        assertEquals("new", tokens.accessToken)
        assertEquals("r2", tokens.refreshToken)
    }

    @Test fun rejectedRefreshSignsOut() = runTest {
        server.enqueue(json(401, """{"success":false}"""))
        server.enqueue(json(401, """{"success":false}"""))
        try {
            api.get<Profile>("me")
            fail("expected Unauthorized")
        } catch (e: ApiException.Unauthorized) {
            assertNull(tokens.accessToken)
            assertNull(tokens.refreshToken)
        }
    }

    @Test fun loginFailureDoesNotTriggerRefresh() = runTest {
        tokens.accessToken = null
        server.enqueue(json(401, """{"success":false,"error":{"code":"INVALID_CREDENTIALS","message":"Invalid email or password"}}"""))
        try {
            api.post<AskRequest, Session>("auth/login", AskRequest("x"))
            fail("expected Server error")
        } catch (e: ApiException.Server) {
            assertEquals("Invalid email or password", e.message)
            assertEquals(1, server.requestCount)
        }
    }

    @Test fun transportFailureIsFriendly() = runTest {
        server.close()
        try {
            api.get<Profile>("me")
            fail("expected Transport")
        } catch (e: ApiException.Transport) {
            assertTrue(e.message!!.startsWith("Can't reach Breno"))
        }
    }

    private fun sse(status: Int, body: String) = MockResponse.Builder().code(status).addHeader("Content-Type", "text/event-stream").body(body).build()

    @Test fun askStreamDeliversChunksThenDone() = runTest {
        server.enqueue(sse(200, "event: chunk\ndata: {\"text\":\"Hello \"}\n\nevent: chunk\ndata: {\"text\":\"world\"}\n\nevent: done\ndata: {\"answer\":\"Hello world\",\"confidence\":0.9}\n\n"))

        val chunks = mutableListOf<String>()
        val answer = api.askStream("hi", "c1") { chunks.add(it) }

        assertEquals(listOf("Hello ", "world"), chunks)
        assertEquals("Hello world", answer.answer)
        val req = server.takeRequest()
        assertEquals("/api/v1/search/ask/stream", req.url.encodedPath)
        assertEquals("hi", req.url.queryParameter("question"))
        assertEquals("c1", req.url.queryParameter("conversation_id"))
        assertEquals("Bearer old", req.headers["Authorization"])
    }

    @Test fun askStreamThrowsWhenFlagDisabled() = runTest {
        // A 403 (streaming_answers off for this org) must throw, not silently
        // return an empty answer — the caller (AskScreen) relies on this to
        // know it should fall back to the blocking POST.
        server.enqueue(json(403, """{"success":false,"error":{"code":"FEATURE_DISABLED","message":"off"}}"""))
        try {
            api.askStream("hi", null) {}
            fail("expected Transport")
        } catch (e: ApiException.Transport) {
            // expected — the caller falls back to the blocking path
        }
    }

    @Test fun askStreamThrowsWhenStreamEndsWithoutDone() = runTest {
        server.enqueue(sse(200, "event: chunk\ndata: {\"text\":\"partial\"}\n\n"))
        try {
            api.askStream("hi", null) {}
            fail("expected Transport")
        } catch (e: ApiException.Transport) {
            // expected — a dropped connection must not resolve as a real answer
        }
    }

    @Test fun askStreamThrowsOnErrorEvent() = runTest {
        server.enqueue(sse(200, "event: error\ndata: {\"message\":\"boom\"}\n\n"))
        try {
            api.askStream("hi", null) {}
            fail("expected Transport")
        } catch (e: ApiException.Transport) {
            // expected
        }
    }

    @Test fun registersDeviceToken() = runTest {
        server.enqueue(json(200, """{"success":true,"data":{"registered":true}}"""))
        val result: Map<String, Boolean> = api.post("devices", DeviceRegisterRequest(token = "tok-1"))
        assertEquals(true, result["registered"])
        val req = server.takeRequest()
        assertEquals("POST", req.method)
        assertEquals("/api/v1/devices", req.url.encodedPath)
        assertEquals("""{"platform":"android","token":"tok-1"}""", req.body?.utf8())
    }

    @Test fun unregistersDeviceToken() = runTest {
        server.enqueue(json(200, """{"success":true,"data":{"unregistered":true}}"""))
        val result: Map<String, Boolean> = api.delete("devices/tok-1")
        assertEquals(true, result["unregistered"])
        val req = server.takeRequest()
        assertEquals("DELETE", req.method)
        assertEquals("/api/v1/devices/tok-1", req.url.encodedPath)
    }
}
