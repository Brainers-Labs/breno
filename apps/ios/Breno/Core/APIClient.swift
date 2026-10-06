import Foundation

enum APIError: Error, Equatable, LocalizedError {
    /// The session is gone (expired, revoked, or the member was removed).
    case unauthorized
    /// The server answered with an error envelope.
    case server(status: Int, code: String?, message: String)
    case transport(String)
    case decoding(String)

    var errorDescription: String? {
        switch self {
        case .unauthorized: return "Your session has ended. Please sign in again."
        case .server(_, _, let message): return message
        case .transport: return "Can't reach Breno. Check your connection and try again."
        case .decoding: return "Breno sent a response this version of the app doesn't understand."
        }
    }
}

/// Talks to the Breno API (/api/v1). Holds the tokens, refreshes the access
/// token once on a 401, and persists tokens in the Keychain.
actor APIClient {
    private(set) var baseURL: URL
    private var accessToken: String?
    private var refreshToken: String?
    private let urlSession: URLSession

    static let decoder: JSONDecoder = {
        let d = JSONDecoder()
        d.keyDecodingStrategy = .convertFromSnakeCase
        d.dateDecodingStrategy = .custom { decoder in
            let raw = try decoder.singleValueContainer().decode(String.self)
            if let date = APIClient.parseDate(raw) { return date }
            throw DecodingError.dataCorrupted(.init(codingPath: decoder.codingPath, debugDescription: "bad date \(raw)"))
        }
        return d
    }()

    static let encoder: JSONEncoder = {
        let e = JSONEncoder()
        e.keyEncodingStrategy = .convertToSnakeCase
        // Matches the decoder and what the Go API expects (RFC 3339, "Z" for
        // UTC) — the default .deferredToDate would send a raw Unix
        // timestamp number instead.
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        e.dateEncodingStrategy = .custom { date, encoder in
            var c = encoder.singleValueContainer()
            try c.encode(f.string(from: date))
        }
        return e
    }()

    /// Go emits RFC 3339 with up to nanosecond precision; Foundation's ISO
    /// formatter only understands milliseconds, so drop the fraction first.
    static func parseDate(_ raw: String) -> Date? {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        let trimmed = raw.replacingOccurrences(of: #"\.\d+"#, with: "", options: .regularExpression)
        return f.date(from: trimmed)
    }

    /// Resolves "documents?limit=5" against "<base>/api/v1/", keeping any
    /// query string intact.
    static func endpoint(_ base: URL, _ path: String) -> URL {
        let root = base.absoluteString.hasSuffix("/") ? base : base.appendingPathComponent("")
        return URL(string: "api/v1/" + path, relativeTo: root)!.absoluteURL
    }

    init(baseURL: URL, urlSession: URLSession = .shared) {
        self.baseURL = baseURL
        self.urlSession = urlSession
        self.accessToken = Keychain.get("access_token")
        self.refreshToken = Keychain.get("refresh_token")
    }

    var hasSession: Bool { accessToken != nil }

    func setBaseURL(_ url: URL) { baseURL = url }

    func store(_ session: Session) {
        accessToken = session.accessToken
        if let r = session.refreshToken { refreshToken = r }
        Keychain.set(accessToken, for: "access_token")
        Keychain.set(refreshToken, for: "refresh_token")
    }

    func clear() {
        accessToken = nil
        refreshToken = nil
        Keychain.set(nil, for: "access_token")
        Keychain.set(nil, for: "refresh_token")
    }

    // MARK: Requests

    func get<T: Decodable>(_ path: String, as: T.Type = T.self) async throws -> T {
        try await send(path, method: "GET", body: nil)
    }

    func post<T: Decodable>(_ path: String, json: some Encodable, as: T.Type = T.self) async throws -> T {
        try await send(path, method: "POST", body: .json(try Self.encoder.encode(json)))
    }

    func post<T: Decodable>(_ path: String, as: T.Type = T.self) async throws -> T {
        try await send(path, method: "POST", body: .json(Data("{}".utf8)))
    }

    func patch<T: Decodable>(_ path: String, json: some Encodable, as: T.Type = T.self) async throws -> T {
        try await send(path, method: "PATCH", body: .json(try Self.encoder.encode(json)))
    }

    func delete<T: Decodable>(_ path: String, as: T.Type = T.self) async throws -> T {
        try await send(path, method: "DELETE", body: nil)
    }

    /// Consumes `GET search/ask/stream` (SSE): `onChunk` fires for each
    /// generation token, then this resolves with the same trust-gated
    /// `Answer` the blocking `POST search/ask` returns, produced after the
    /// grounding audit on the server — exactly like the blocking path, just
    /// with the text arriving incrementally. Throws (rather than degrading
    /// silently) on anything short of a clean `done` event — no auth retry,
    /// unlike `send`, since the caller falls back to the blocking POST on any
    /// failure, which goes through the normal 401-refresh path.
    func askStream(question: String, conversationId: String?, onChunk: @escaping @MainActor (String) -> Void) async throws -> Answer {
        guard var comps = URLComponents(url: Self.endpoint(baseURL, "search/ask/stream"), resolvingAgainstBaseURL: false) else {
            throw APIError.transport("bad stream URL")
        }
        var items = [URLQueryItem(name: "question", value: question)]
        if let conversationId { items.append(URLQueryItem(name: "conversation_id", value: conversationId)) }
        comps.queryItems = items
        guard let url = comps.url else { throw APIError.transport("bad stream URL") }

        var req = URLRequest(url: url)
        req.timeoutInterval = 60
        req.setValue("text/event-stream", forHTTPHeaderField: "Accept")
        if let accessToken { req.setValue("Bearer \(accessToken)", forHTTPHeaderField: "Authorization") }

        let bytes: URLSession.AsyncBytes
        let response: URLResponse
        do {
            (bytes, response) = try await urlSession.bytes(for: req)
        } catch {
            throw APIError.transport(error.localizedDescription)
        }
        guard let http = response as? HTTPURLResponse, http.statusCode == 200,
              (http.value(forHTTPHeaderField: "Content-Type") ?? "").contains("text/event-stream") else {
            throw APIError.transport("streaming unavailable")
        }

        struct ChunkEvent: Decodable { let text: String }
        var eventName = "message"
        var final: Answer?
        var streamFailed = false
        for try await line in bytes.lines {
            if line.isEmpty {
                eventName = "message"
                continue
            }
            if line.hasPrefix("event: ") {
                eventName = String(line.dropFirst(7))
            } else if line.hasPrefix("data: ") {
                let data = Data(line.dropFirst(6).utf8)
                switch eventName {
                case "chunk":
                    if let chunk = try? JSONDecoder().decode(ChunkEvent.self, from: data) { await onChunk(chunk.text) }
                case "done":
                    final = try? Self.decoder.decode(Answer.self, from: data)
                case "error":
                    streamFailed = true
                default:
                    break
                }
            }
        }
        guard let final, !streamFailed else { throw APIError.transport("stream ended without an answer") }
        return final
    }

    func upload<T: Decodable>(_ path: String, fileURL: URL, mimeType: String, as: T.Type = T.self) async throws -> T {
        try await upload(path, data: try Data(contentsOf: fileURL), filename: fileURL.lastPathComponent, mimeType: mimeType)
    }

    /// Multipart upload of in-memory bytes as the form field "file".
    func upload<T: Decodable>(_ path: String, data: Data, filename: String, mimeType: String, as: T.Type = T.self) async throws -> T {
        let boundary = "breno-\(UUID().uuidString)"
        var body = Data()
        body.append("--\(boundary)\r\n")
        body.append("Content-Disposition: form-data; name=\"file\"; filename=\"\(filename)\"\r\n")
        body.append("Content-Type: \(mimeType)\r\n\r\n")
        body.append(data)
        body.append("\r\n--\(boundary)--\r\n")
        return try await send(path, method: "POST", body: .multipart(body, boundary: boundary))
    }

    private enum Body {
        case json(Data)
        case multipart(Data, boundary: String)
    }

    private func send<T: Decodable>(_ path: String, method: String, body: Body?, retried: Bool = false) async throws -> T {
        var req = URLRequest(url: Self.endpoint(baseURL, path))
        req.httpMethod = method
        req.timeoutInterval = 60
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        if let accessToken { req.setValue("Bearer \(accessToken)", forHTTPHeaderField: "Authorization") }
        switch body {
        case .json(let data):
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = data
        case .multipart(let data, let boundary):
            req.setValue("multipart/form-data; boundary=\(boundary)", forHTTPHeaderField: "Content-Type")
            req.httpBody = data
        case nil:
            break
        }

        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await urlSession.data(for: req)
        } catch {
            throw APIError.transport(error.localizedDescription)
        }
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0

        if status == 401 && !path.hasPrefix("auth/") {
            if !retried, await refresh() {
                return try await send(path, method: method, body: body, retried: true)
            }
            clear()
            throw APIError.unauthorized
        }
        return try Self.decodeEnvelope(data, status: status)
    }

    static func decodeEnvelope<T: Decodable>(_ data: Data, status: Int) throws -> T {
        let envelope: Envelope<T>
        do {
            envelope = try decoder.decode(Envelope<T>.self, from: data)
        } catch {
            if !(200..<300).contains(status) {
                throw APIError.server(status: status, code: nil, message: "Something went wrong (\(status)).")
            }
            throw APIError.decoding(String(describing: error))
        }
        guard (200..<300).contains(status), envelope.success, let value = envelope.data else {
            throw APIError.server(
                status: status,
                code: envelope.error?.code,
                message: envelope.error?.message ?? "Something went wrong (\(status)).")
        }
        return value
    }

    /// Rotates the tokens with the refresh token. False when there is none or
    /// it was rejected.
    private func refresh() async -> Bool {
        guard let refreshToken else { return false }
        var req = URLRequest(url: Self.endpoint(baseURL, "auth/refresh"))
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try? JSONSerialization.data(withJSONObject: ["refresh_token": refreshToken])
        guard let (data, response) = try? await urlSession.data(for: req),
              (response as? HTTPURLResponse)?.statusCode == 200,
              let session: Session = try? Self.decodeEnvelope(data, status: 200) else { return false }
        store(session)
        return true
    }
}

private extension Data {
    mutating func append(_ string: String) { append(Data(string.utf8)) }
}
