import Foundation

// Wire models for the Breno API (/api/v1). Field names mirror the Go JSON tags
// — see docs/openapi.yaml. Decoding uses convertFromSnakeCase.

/// Every API response is wrapped in this envelope.
struct Envelope<T: Decodable>: Decodable {
    let success: Bool
    let data: T?
    let error: APIErrorBody?
}

struct APIErrorBody: Decodable, Equatable {
    let code: String?
    let message: String?
}

/// Session returned by login, refresh and workspace switch.
struct Session: Codable, Equatable {
    let accessToken: String
    let refreshToken: String?
    let userId: String?
    let orgId: String?
    /// The caller's role in the active workspace: owner | admin | member | viewer.
    let role: String?
    /// solo | team | organization | enterprise
    let plan: String?
}

struct Profile: Decodable, Equatable {
    let id: String
    let email: String
    let name: String
    let role: String
    let plan: String?
}

struct WorkspaceSummary: Decodable, Identifiable, Equatable {
    let orgId: String
    let name: String
    let plan: String
    let memberCount: Int?
    let role: String
    let isActive: Bool

    var id: String { orgId }

    /// "Just you" for a workspace of one, "12 people" otherwise.
    var sizeLabel: String {
        let n = memberCount ?? 1
        return n <= 1 ? "Just you" : "\(n) people"
    }
}

struct WorkspaceList: Decodable {
    let organizations: [WorkspaceSummary]
}

struct Briefing: Decodable, Equatable {
    struct Event: Decodable, Identifiable, Equatable {
        let id: String
        let title: String
        let startTime: Date
        let endTime: Date
        let location: String?
        let attendees: [String]?
    }

    struct Obligation: Decodable, Identifiable, Equatable {
        let id: String
        let text: String
        let due: String?
        let overdue: Bool
    }

    let date: String
    let greeting: String?
    let executiveSummary: String?
    let schedule: [Event]?
    let obligations: [Obligation]?
    let recentDecisions: [String]?
    let activeFocus: [String]?
}

struct AskRequest: Encodable {
    let question: String
    var conversationId: String?
}

struct Answer: Decodable, Equatable {
    struct Evidence: Decodable, Identifiable, Equatable {
        let chunkId: String
        let documentId: String
        let text: String
        let method: String?
        var id: String { chunkId }
    }

    let answer: String
    let confidence: Double
    let evidence: [Evidence]?
    let historyId: String?
    let suggestions: [String]?
    let insufficientEvidence: Bool?
    /// What the workspace remembered that the answer used.
    let context: AnswerContext?
}

/// The answer's context packet: remembered facts with when they were true,
/// changes and decisions (visible provenance).
struct AnswerContext: Decodable, Equatable {
    struct Intent: Decodable, Equatable {
        let kind: String
        let asOf: Date?
        let since: Date?
    }

    struct Fact: Decodable, Identifiable, Equatable {
        let id: String
        let text: String
        let validFrom: Date
        let validUntil: Date?
        let `private`: Bool
        let kind: String
    }

    struct Change: Decodable, Equatable {
        let kind: String
        let fact: Fact
        let previous: Fact?
    }

    struct Decision: Decodable, Identifiable, Equatable {
        let id: String
        let name: String
        let rationale: String?
        let rejectedAlternatives: [String]?
        let decidedAt: Date
        let sourceType: String
    }

    let intent: Intent
    let facts: [Fact]?
    let laterVersions: [Fact]?
    let changes: [Change]?
    let decisions: [Decision]?

    /// Facts worth showing (not echoes of earlier answers).
    var shownFacts: [Fact] { (facts ?? []).filter { $0.kind != "previous_answer" } }

    var isEmpty: Bool { shownFacts.isEmpty && (changes ?? []).isEmpty && (decisions ?? []).isEmpty }
}

/// One row of GET /documents — a knowledge item, newest first.
struct DocumentSummary: Decodable, Identifiable, Equatable {
    let id: String
    let title: String
    /// queued | text_extracted | processing | completed | failed
    let status: String
    let createdAt: Date

    var isReady: Bool { status == "completed" }
    var isFailed: Bool { status == "failed" }
}

/// Response of POST /documents/upload.
struct UploadResult: Decodable, Equatable {
    let id: String
    let status: String
    let jobId: String?
    /// The workspace already held these exact bytes; `id` is that document
    /// and nothing new was stored.
    let duplicate: Bool?
    /// The bytes matched a document whose processing had failed, and it was
    /// queued again instead.
    let reprocessed: Bool?
}

/// POST /documents/capture — a link for Breno to read into the library.
struct LinkCaptureRequest: Encodable {
    let url: String
}

/// Response of POST /documents/capture.
struct LinkCaptureResult: Decodable, Equatable {
    let documentId: String
    let jobId: String?
    let status: String?
    /// Not sent by the API today; honoured if it starts to.
    let duplicate: Bool?
}

struct Transcript: Decodable, Equatable {
    let text: String
    let durationSeconds: Int?
}

struct PhotoDescription: Decodable, Equatable {
    let text: String
}

/// A promise Breno is tracking (GET /commitments) — the full list, unlike
/// the briefing's "due soon" slice.
///
/// The Go API tags these fields plain camelCase (`dueAt`, `artifactID`,
/// `artifactTitle`), not snake_case — convertFromSnakeCase is a no-op on a
/// key with no underscore, so these property names must match exactly,
/// capital ID included.
struct Commitment: Decodable, Identifiable, Equatable {
    let id: String
    let text: String
    let dueAt: Date?
    let status: String // pending | resurfaced | done
    let artifactID: String?
    let artifactTitle: String?
}

struct UpdateCommitmentRequest: Encodable {
    var status: String?
    var due: Date?
}

/// POST /devices — this device's push token, re-sent on every app launch.
struct DeviceRegisterRequest: Encodable {
    let platform = "ios"
    let token: String
}

/// One entry in the approvals inbox (/approvals): a connector action or a
/// workflow step waiting for someone with authority.
struct ApprovalItem: Decodable, Identifiable, Equatable {
    let id: String
    let subjectType: String
    let subjectId: String
    let title: String
    /// low | medium | high | critical
    let risk: String
    let requestedBy: String?
    /// user | agent | workflow
    let requestedByKind: String
    let agentVersion: Int?
    let reason: String
    let payload: JSONValue?
    let approverRoles: [String]
    let requesterMayApprove: Bool
    let status: String
    let expiresAt: Date
    let createdAt: Date
    /// Whether the signed-in member may approve or reject it.
    let canDecide: Bool

    /// "Agent · v2", "Workflow", "You", "A teammate".
    func requesterLabel(me: String?) -> String {
        switch requestedByKind {
        case "agent": return "Agent" + (agentVersion.map { " · v\($0)" } ?? "")
        case "workflow": return "Workflow"
        default: return requestedBy != nil && requestedBy == me ? "You" : "A teammate"
        }
    }

    /// Who may decide, for people who can't.
    var whoCanDecide: String {
        let roles = approverRoles.map { $0 + "s" }.joined(separator: " or ")
        if requesterMayApprove && !roles.isEmpty { return "The requester or workspace \(roles) can decide this." }
        if requesterMayApprove { return "The person who requested it can decide this." }
        return "Workspace \(roles) can decide this."
    }
}

/// Response of POST /approvals/{id}/approve|reject.
struct DecisionResult: Decodable, Equatable {
    /// Set when the decision was recorded but applying it failed (e.g. the
    /// integration isn't connected, so nothing was sent).
    let subjectError: String?
}

/// Arbitrary JSON (action payloads), rendered as key/value lines.
enum JSONValue: Decodable, Equatable {
    case string(String), number(Double), bool(Bool), object([String: JSONValue]), array([JSONValue]), null

    init(from decoder: Decoder) throws {
        let c = try decoder.singleValueContainer()
        if c.decodeNil() { self = .null }
        else if let v = try? c.decode(Bool.self) { self = .bool(v) }
        else if let v = try? c.decode(Double.self) { self = .number(v) }
        else if let v = try? c.decode(String.self) { self = .string(v) }
        else if let v = try? c.decode([JSONValue].self) { self = .array(v) }
        else { self = .object(try c.decode([String: JSONValue].self)) }
    }

    var displayString: String {
        switch self {
        case .string(let s): return s
        case .number(let n): return n.rounded() == n ? String(Int(n)) : String(n)
        case .bool(let b): return b ? "yes" : "no"
        case .null: return "—"
        case .array(let a): return a.map(\.displayString).joined(separator: ", ")
        case .object(let o): return o.keys.sorted().map { "\($0): \(o[$0]!.displayString)" }.joined(separator: "\n")
        }
    }

    /// Top-level fields of an object payload, sorted for stable display.
    var fields: [(String, String)] {
        guard case .object(let o) = self else { return [("value", displayString)] }
        return o.keys.sorted().map { ($0, o[$0]!.displayString) }
    }
}
