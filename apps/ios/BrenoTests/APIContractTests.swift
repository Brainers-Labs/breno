import XCTest
@testable import Breno

/// Decodes payloads shaped exactly like the Go API's JSON (see
/// docs/openapi.yaml and the Go structs' json tags) so contract drift shows up
/// here rather than as a blank screen.
final class APIContractTests: XCTestCase {
    private func decode<T: Decodable>(_ json: String, status: Int = 200) throws -> T {
        try APIClient.decodeEnvelope(Data(json.utf8), status: status)
    }

    func testLoginSession() throws {
        let s: Session = try decode(#"{"success":true,"data":{"access_token":"a","refresh_token":"r","user_id":"u","org_id":"o","role":"owner","plan":"solo","onboarding_completed":true,"card_tour_completed":false,"email_verified":true}}"#)
        XCTAssertEqual(s.accessToken, "a")
        XCTAssertEqual(s.role, "owner")
        XCTAssertEqual(s.plan, "solo")
    }

    func testWorkspaceList() throws {
        let list: WorkspaceList = try decode(#"{"success":true,"data":{"organizations":[{"org_id":"1","name":"Maya's workspace","plan":"solo","member_count":1,"role":"owner","is_active":true},{"org_id":"2","name":"Acme","plan":"team","member_count":12,"role":"member","is_active":false}]}}"#)
        XCTAssertEqual(list.organizations.count, 2)
        XCTAssertEqual(list.organizations[0].sizeLabel, "Just you")
        XCTAssertEqual(list.organizations[1].sizeLabel, "12 people")
    }

    func testPhotoDescription() throws {
        let d: PhotoDescription = try decode(#"{"success":true,"data":{"text":"Order #1042, $120.00, Paid"}}"#)
        XCTAssertEqual(d.text, "Order #1042, $120.00, Paid")
    }

    func testCommitmentDecoding() throws {
        // The Go API tags these plain camelCase, not snake_case — including
        // "artifactID" (capital ID) — so this pins that convertFromSnakeCase
        // doesn't mangle it and the Swift property names must match exactly.
        let list: [Commitment] = try decode(#"{"success":true,"data":[{"id":"c1","text":"Send the deck","dueAt":"2026-10-01T09:00:00Z","status":"pending","artifactID":"doc1","artifactTitle":"Q4 Deck"}]}"#)
        let c = try XCTUnwrap(list.first)
        XCTAssertEqual(c.text, "Send the deck")
        XCTAssertEqual(c.status, "pending")
        XCTAssertEqual(c.artifactID, "doc1")
        XCTAssertNotNil(c.dueAt)
    }

    func testUpdateCommitmentRequestEncodesDateAsRFC3339() throws {
        // The default JSONEncoder date strategy sends a Unix timestamp
        // number, which the Go API can't parse as time.Time — this locks in
        // the custom RFC 3339 strategy APIClient.encoder actually uses.
        let due = APIClient.parseDate("2026-10-05T09:00:00Z")!
        let data = try APIClient.encoder.encode(UpdateCommitmentRequest(status: nil, due: due))
        let json = try XCTUnwrap(String(data: data, encoding: .utf8))
        XCTAssertEqual(json, #"{"due":"2026-10-05T09:00:00Z"}"#)
    }

    func testDeviceRegisterRequestEncoding() throws {
        let data = try APIClient.encoder.encode(DeviceRegisterRequest(token: "abc123"))
        let obj = try JSONSerialization.jsonObject(with: data) as! [String: Any]
        XCTAssertEqual(obj["platform"] as? String, "ios")
        XCTAssertEqual(obj["token"] as? String, "abc123")
    }

    func testBriefingWithNanosecondDates() throws {
        let b: Briefing = try decode(#"{"success":true,"data":{"date":"2026-09-25","greeting":"Good morning","executive_summary":"Two things today.","schedule":[{"id":"e1","title":"Product sync","start_time":"2026-09-25T10:00:00.123456789Z","end_time":"2026-09-25T11:00:00Z","attendees":[]}],"obligations":[{"id":"c1","text":"Send the proposal","overdue":false}],"recent_decisions":["Ship on Oct 12"],"active_focus":[],"generated_at":"2026-09-25T06:00:00.5+01:00"}}"#)
        XCTAssertEqual(b.schedule?.first?.title, "Product sync")
        XCTAssertEqual(b.obligations?.first?.text, "Send the proposal")
        XCTAssertEqual(b.recentDecisions, ["Ship on Oct 12"])
    }

    func testAnswerWithEvidence() throws {
        let a: Answer = try decode(#"{"success":true,"data":{"answer":"October 12.","confidence":0.82,"search_mode":"hybrid","prompt_version":"v","model_version":"m","retrieval_version":"r","processing_time_ms":12,"evidence":[{"chunk_id":"c1","document_id":"d1","text":"Ahmed agreed…","method":"semantic","semantic_score":0.9,"keyword_score":0,"graph_score":0,"freshness_score":1,"confidence_score":0.8,"final_score":0.85}],"history_id":"h1","suggestions":[]}}"#)
        XCTAssertEqual(a.answer, "October 12.")
        XCTAssertEqual(a.evidence?.first?.documentId, "d1")
    }

    func testApprovalsInbox() throws {
        let items: [ApprovalItem] = try decode(##"{"success":true,"data":[{"id":"ap1","org_id":"o","subject_type":"action","subject_id":"a1","title":"Slack · post","risk":"medium","requested_by":"u1","requested_by_kind":"agent","agent_definition_id":"d1","agent_version":2,"reason":"Friday update","payload":{"text":"Weekly summary","channel":"#team"},"evidence":[],"approver_roles":["owner","admin"],"requester_may_approve":true,"policy_decision":{"outcome":"approve"},"status":"pending","expires_at":"2026-09-26T09:00:00.123456Z","decision_note":"","created_at":"2026-09-25T09:00:00Z","updated_at":"2026-09-25T09:00:00Z","expired":false,"can_decide":true}]}"##)
        XCTAssertEqual(items.first?.title, "Slack · post")
        XCTAssertEqual(items.first?.requesterLabel(me: "someone-else"), "Agent · v2")
        XCTAssertEqual(items.first?.payload?.fields.map(\.0), ["channel", "text"])
        XCTAssertTrue(items.first?.canDecide ?? false)
        XCTAssertEqual(items.first?.whoCanDecide, "The requester or workspace owners or admins can decide this.")
    }

    func testDecisionReportsWhatDidNotHappen() throws {
        let r: DecisionResult = try decode(#"{"success":true,"data":{"approval":{"id":"ap1","status":"approved"},"subject_error":"Slack isn't connected for this workspace, so nothing was sent"}}"#)
        XCTAssertEqual(r.subjectError, "Slack isn't connected for this workspace, so nothing was sent")
    }

    func testAnswerContextPacket() throws {
        let a: Answer = try decode(##"{"success":true,"data":{"answer":"Policy A in March.","confidence":0.7,"evidence":[],"history_id":"h","context":{"intent":{"kind":"as_of","as_of":"2026-03-31T23:59:59.999999999Z","terms":["pricing"]},"facts":[{"id":"f1","key":"policy:pricing","text":"Pricing Policy A","status":"Superseded","valid_from":"2026-01-01T00:00:00Z","valid_until":"2026-07-01T00:00:00Z","observed_at":"2026-09-25T10:00:00.123Z","verification":"unverified","confidence":1,"private":false,"kind":"fact"},{"id":"q1","key":"qa:1","text":"Previously asked","status":"Observed","valid_from":"2026-09-01T00:00:00Z","observed_at":"2026-09-01T00:00:00Z","verification":"unverified","confidence":1,"private":true,"kind":"previous_answer"}],"later_versions":[{"id":"f2","key":"policy:pricing","text":"Pricing Policy B","status":"Observed","valid_from":"2026-07-01T00:00:00Z","observed_at":"2026-09-25T10:00:00Z","verification":"unverified","confidence":1,"private":false,"kind":"fact"}],"decisions":[{"id":"d1","name":"Move discount to 20%","rationale":"Churn","decided_at":"2026-06-20T00:00:00Z","status":"active","source_type":"meeting"}]}}}"##)
        let c = try XCTUnwrap(a.context)
        XCTAssertEqual(c.intent.kind, "as_of")
        XCTAssertEqual(c.shownFacts.map(\.text), ["Pricing Policy A"])
        XCTAssertNotNil(c.shownFacts.first?.validUntil)
        XCTAssertEqual(c.laterVersions?.first?.text, "Pricing Policy B")
        XCTAssertEqual(c.decisions?.first?.sourceType, "meeting")
        XCTAssertFalse(c.isEmpty)
    }

    func testErrorEnvelopeSurfacesServerMessage() {
        XCTAssertThrowsError(try decode(#"{"success":false,"error":{"code":"READ_ONLY_ROLE","message":"Viewers can't make changes in this workspace"}}"#, status: 403) as Session) { error in
            XCTAssertEqual(error as? APIError, .server(status: 403, code: "READ_ONLY_ROLE", message: "Viewers can't make changes in this workspace"))
        }
    }

    func testEndpointKeepsQueryAndBasePath() {
        XCTAssertEqual(APIClient.endpoint(URL(string: "http://localhost:8080")!, "commitments/due?horizon=24h").absoluteString,
                       "http://localhost:8080/api/v1/commitments/due?horizon=24h")
        XCTAssertEqual(APIClient.endpoint(URL(string: "https://example.com/breno/")!, "me").absoluteString,
                       "https://example.com/breno/api/v1/me")
    }

    func testUploadResultFlagsDuplicate() throws {
        let r: UploadResult = try decode(#"{"success":true,"data":{"id":"d0","status":"completed","job_id":"","duplicate":true,"metadata":{"filename":"n.md","mime_type":"text/plain","size":5,"content_hash":"h","word_count":0,"character_count":0,"page_count":0},"created_at":"2026-10-01T10:00:00Z"}}"#)
        XCTAssertEqual(r.id, "d0")
        XCTAssertEqual(r.duplicate, true)
        XCTAssertNil(r.reprocessed)
    }

    func testLinkCaptureResult() throws {
        let r: LinkCaptureResult = try decode(#"{"success":true,"data":{"document_id":"d2","job_id":"j2","status":"queued"}}"#)
        XCTAssertEqual(r.documentId, "d2")
        XCTAssertEqual(r.jobId, "j2")
    }
}
