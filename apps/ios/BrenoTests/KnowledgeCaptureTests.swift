import XCTest
@testable import Breno

/// Answers every request from a canned (status, body) and records what was
/// sent, so the capture path can be checked against the exact wire shape.
final class StubURLProtocol: URLProtocol {
    nonisolated(unsafe) static var responses: [(Int, String)] = []
    nonisolated(unsafe) static var requests: [(URLRequest, Data)] = []

    static func reset(_ responses: [(Int, String)]) {
        self.responses = responses
        requests = []
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        // URLSession hands a protocol the body as a stream, not httpBody.
        var body = request.httpBody ?? Data()
        if body.isEmpty, let stream = request.httpBodyStream {
            stream.open()
            var buf = [UInt8](repeating: 0, count: 4096)
            while stream.hasBytesAvailable {
                let n = stream.read(&buf, maxLength: buf.count)
                if n <= 0 { break }
                body.append(buf, count: n)
            }
            stream.close()
        }
        Self.requests.append((request, body))
        let (status, json) = Self.responses.isEmpty ? (500, "{}") : Self.responses.removeFirst()
        let resp = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: resp, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(json.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}

final class KnowledgeCaptureTests: XCTestCase {
    private func stubbedAPI() -> APIClient {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [StubURLProtocol.self]
        return APIClient(baseURL: URL(string: "http://breno.test")!, urlSession: URLSession(configuration: config))
    }

    private let uploadAdded = #"{"success":true,"data":{"id":"d1","status":"queued","job_id":"j1","duplicate":false,"metadata":{"filename":"x.md","mime_type":"text/plain","size":10,"content_hash":"h","word_count":0,"character_count":0,"page_count":0},"created_at":"2026-10-06T10:00:00.123456Z"}}"#

    // MARK: Request shape

    func testNoteUploadsMarkdownToDocuments() async throws {
        StubURLProtocol.reset([(201, uploadAdded)])
        let outcome = try await KnowledgeCapture.save("Ahmed agreed the API deadline is October 12.", using: stubbedAPI())

        XCTAssertEqual(outcome, .added)
        XCTAssertEqual(outcome.message, "Added to your knowledge.")
        let (req, body) = try XCTUnwrap(StubURLProtocol.requests.first)
        XCTAssertEqual(StubURLProtocol.requests.count, 1)
        XCTAssertEqual(req.httpMethod, "POST")
        XCTAssertEqual(req.url?.path, "/api/v1/documents/upload")
        XCTAssertTrue(req.value(forHTTPHeaderField: "Content-Type")?.hasPrefix("multipart/form-data; boundary=") ?? false)
        let text = try XCTUnwrap(String(data: body, encoding: .utf8))
        XCTAssertTrue(text.contains(#"name="file"; filename="Ahmed agreed the API deadline is October 12.md""#), text)
        XCTAssertTrue(text.contains("Content-Type: text/markdown"))
        XCTAssertTrue(text.contains("\r\n\r\nAhmed agreed the API deadline is October 12.\n\r\n--"))
        XCTAssertFalse(text.contains("intelligence/memory"))
    }

    func testDuplicateUploadSaysAlreadyInKnowledge() async throws {
        StubURLProtocol.reset([(201, #"{"success":true,"data":{"id":"d0","status":"completed","job_id":"","duplicate":true,"created_at":"2026-10-01T10:00:00Z"}}"#)])
        let outcome = try await KnowledgeCapture.save("Same note again", using: stubbedAPI())
        XCTAssertEqual(outcome, .duplicate)
        XCTAssertEqual(outcome.message, "Already in your knowledge.")
    }

    func testReprocessedUpload() async throws {
        StubURLProtocol.reset([(201, #"{"success":true,"data":{"id":"d0","status":"queued","job_id":"j2","duplicate":false,"reprocessed":true,"created_at":"2026-10-01T10:00:00Z"}}"#)])
        let outcome = try await KnowledgeCapture.save("Failed earlier", using: stubbedAPI())
        XCTAssertEqual(outcome, .reprocessed)
    }

    func testLinkGoesToCapture() async throws {
        StubURLProtocol.reset([(202, #"{"success":true,"data":{"document_id":"d2","job_id":"j2","status":"queued"}}"#)])
        let outcome = try await KnowledgeCapture.save("  https://example.com/post?id=1 \n", using: stubbedAPI())

        XCTAssertEqual(outcome, .linkQueued)
        let (req, body) = try XCTUnwrap(StubURLProtocol.requests.first)
        XCTAssertEqual(req.url?.path, "/api/v1/documents/capture")
        XCTAssertEqual(req.value(forHTTPHeaderField: "Content-Type"), "application/json")
        let obj = try XCTUnwrap(JSONSerialization.jsonObject(with: body) as? [String: String])
        XCTAssertEqual(obj, ["url": "https://example.com/post?id=1"])
    }

    func testServerErrorSurfaces() async {
        StubURLProtocol.reset([(400, #"{"success":false,"error":{"code":"INGESTION_FAILED","message":"validation error"}}"#)])
        do {
            _ = try await KnowledgeCapture.save("Something", using: stubbedAPI())
            XCTFail("expected an error")
        } catch {
            XCTAssertEqual(error as? APIError, .server(status: 400, code: "INGESTION_FAILED", message: "validation error"))
        }
    }

    // MARK: Pure helpers

    func testLinkDetection() {
        XCTAssertEqual(KnowledgeCapture.link(in: "https://example.com")?.absoluteString, "https://example.com")
        XCTAssertNotNil(KnowledgeCapture.link(in: "http://example.com/a"))
        XCTAssertNil(KnowledgeCapture.link(in: "Read https://example.com later"))
        XCTAssertNil(KnowledgeCapture.link(in: "example.com"))
        XCTAssertNil(KnowledgeCapture.link(in: "ftp://example.com/file"))
        XCTAssertNil(KnowledgeCapture.link(in: ""))
    }

    func testNoteFilenamePassesServerValidator() throws {
        // Mirrors apps/api validators: ^[a-zA-Z0-9_\-. ]+$, no "..", ".md" extension.
        let allowed = try NSRegularExpression(pattern: #"^[a-zA-Z0-9_\-. ]+$"#)
        let now = APIClient.parseDate("2026-10-06T14:30:00Z")!
        let cases = [
            "Ahmed's plan: ship v2.0 / 3.0 on Oct 12!",
            "# Heading\nbody",
            "\n\n   \nSecond line wins",
            "مرحبا بالعالم",
            String(repeating: "word ", count: 40),
            "..",
        ]
        for input in cases {
            let name = KnowledgeCapture.noteFilename(for: input, now: now)
            XCTAssertTrue(name.hasSuffix(".md"), name)
            XCTAssertFalse(name.dropLast(3).contains("."), name)
            XCTAssertFalse(name.contains(".."), name)
            XCTAssertLessThanOrEqual(name.count, 63, name)
            XCTAssertNotNil(allowed.firstMatch(in: name, range: NSRange(name.startIndex..., in: name)), name)
        }
        XCTAssertEqual(KnowledgeCapture.noteFilename(for: "Ahmed's plan: ship v2.0 / 3.0 on Oct 12!", now: now), "Ahmeds plan ship v2 0 3 0 on Oct 12.md")
        XCTAssertEqual(KnowledgeCapture.noteFilename(for: "# Heading\nbody", now: now), "Heading.md")
        XCTAssertTrue(KnowledgeCapture.noteFilename(for: "مرحبا", now: now).hasPrefix("Note 2026-10-06 "))
    }

    func testNoteBodyIsDeterministicAndSniffable() {
        XCTAssertEqual(KnowledgeCapture.noteBody("  hello  "), KnowledgeCapture.noteBody("hello"))
        XCTAssertEqual(String(data: KnowledgeCapture.noteBody("hello"), encoding: .utf8), "hello\n")
        XCTAssertGreaterThanOrEqual(KnowledgeCapture.noteBody("ok").count, 4)
    }

    // MARK: Home's recent list

    func testDocumentListDecodes() throws {
        let docs: [DocumentSummary] = try APIClient.decodeEnvelope(Data(#"{"success":true,"data":[{"id":"d1","org_id":"o","title":"Q4 plan","status":"completed","content_hash":"h","created_at":"2026-10-06T10:00:00.123456789Z","updated_at":"2026-10-06T10:00:00Z","tags":null,"content_editable":false},{"id":"d2","org_id":"o","title":"Voice note","status":"queued","content_hash":"h2","created_at":"2026-10-06T11:00:00Z","updated_at":"2026-10-06T11:00:00Z","tags":[],"content_editable":true}],"meta":{"limit":5,"offset":0,"count":2}}"#.utf8), status: 200)
        XCTAssertEqual(docs.map(\.title), ["Q4 plan", "Voice note"])
        XCTAssertTrue(docs[0].isReady)
        XCTAssertFalse(docs[1].isReady)
        XCTAssertFalse(docs[1].isFailed)
    }
}
