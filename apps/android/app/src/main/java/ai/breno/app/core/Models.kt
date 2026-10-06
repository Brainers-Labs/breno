package ai.breno.app.core

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonNames
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.doubleOrNull
import java.time.OffsetDateTime

// Wire models for the Breno API (/api/v1). Property names are camelCase and
// map to the Go JSON tags through the snake_case naming strategy in ApiClient
// — see docs/openapi.yaml.

/** Every API response is wrapped in this envelope. */
@Serializable
data class Envelope<T>(val success: Boolean = false, val data: T? = null, val error: ErrorBody? = null)

@Serializable
data class ErrorBody(val code: String? = null, val message: String? = null)

/** Session returned by login, refresh and workspace switch. */
@Serializable
data class Session(
    val accessToken: String,
    val refreshToken: String? = null,
    val userId: String? = null,
    val orgId: String? = null,
    /** The caller's role in the active workspace: owner | admin | member | viewer. */
    val role: String? = null,
    /** solo | team | organization | enterprise */
    val plan: String? = null,
)

@Serializable
data class Profile(val id: String, val email: String, val name: String = "", val role: String = "member", val plan: String? = null)

@Serializable
data class WorkspaceSummary(
    val orgId: String,
    val name: String,
    val plan: String = "solo",
    val memberCount: Int? = null,
    val role: String = "member",
    val isActive: Boolean = false,
) {
    /** "Just you" for a workspace of one, "12 people" otherwise. */
    val sizeLabel: String
        get() {
            val n = memberCount ?: 1
            return if (n <= 1) "Just you" else "$n people"
        }
}

@Serializable
data class WorkspaceList(val organizations: List<WorkspaceSummary> = emptyList())

@Serializable
data class Briefing(
    val date: String = "",
    val greeting: String? = null,
    val executiveSummary: String? = null,
    val schedule: List<Event>? = null,
    val obligations: List<Obligation>? = null,
    val recentDecisions: List<String>? = null,
    val activeFocus: List<String>? = null,
) {
    @Serializable
    data class Event(
        val id: String,
        val title: String,
        val startTime: String,
        val endTime: String? = null,
        val location: String? = null,
        val attendees: List<String>? = null,
    ) {
        val start: OffsetDateTime? get() = parseApiDate(startTime)
    }

    @Serializable
    data class Obligation(val id: String, val text: String, val due: String? = null, val overdue: Boolean = false)
}

@Serializable
data class AskRequest(val question: String, val conversationId: String? = null)

@Serializable
data class Answer(
    val answer: String,
    val confidence: Double = 0.0,
    val evidence: List<Evidence>? = null,
    val historyId: String? = null,
    val suggestions: List<String>? = null,
    val insufficientEvidence: Boolean? = null,
    /** What the workspace remembered that the answer used. */
    val context: AnswerContext? = null,
) {
    @Serializable
    data class Evidence(val chunkId: String, val documentId: String = "", val text: String = "", val method: String? = null)
}

/**
 * The answer's context packet: remembered facts with when they were true,
 * changes and decisions (visible provenance).
 */
@Serializable
data class AnswerContext(
    val intent: Intent,
    val facts: List<Fact>? = null,
    val laterVersions: List<Fact>? = null,
    val changes: List<Change>? = null,
    val decisions: List<Decision>? = null,
) {
    @Serializable
    data class Intent(val kind: String, val asOf: String? = null, val since: String? = null)

    @Serializable
    data class Fact(
        val id: String,
        val text: String,
        val validFrom: String,
        val validUntil: String? = null,
        val private: Boolean = false,
        val kind: String = "fact",
    )

    @Serializable
    data class Change(val kind: String, val fact: Fact, val previous: Fact? = null)

    @Serializable
    data class Decision(
        val id: String,
        val name: String,
        val rationale: String? = null,
        val rejectedAlternatives: List<String>? = null,
        val decidedAt: String,
        val sourceType: String = "user",
    )

    /** Facts worth showing (not echoes of earlier answers). */
    val shownFacts: List<Fact> get() = facts.orEmpty().filter { it.kind != "previous_answer" }

    val isEmpty: Boolean get() = shownFacts.isEmpty() && changes.isNullOrEmpty() && decisions.isNullOrEmpty()
}

/** One row of GET /documents — a knowledge item, newest first. */
@Serializable
data class DocumentSummary(
    val id: String,
    val title: String = "",
    /** queued | text_extracted | processing | completed | failed */
    val status: String = "",
    val createdAt: String = "",
) {
    val isReady: Boolean get() = status == "completed"
    val isFailed: Boolean get() = status == "failed"
    val created: OffsetDateTime? get() = parseApiDate(createdAt)
}

/** Response of POST /documents/upload. */
@Serializable
data class UploadResult(
    val id: String,
    val status: String = "",
    val jobId: String? = null,
    /** The workspace already held these exact bytes; [id] is that document and nothing new was stored. */
    val duplicate: Boolean = false,
    /** The bytes matched a document whose processing had failed, and it was queued again instead. */
    val reprocessed: Boolean = false,
)

/** POST /documents/capture — a link for Breno to read into the library. */
@Serializable
data class LinkCaptureRequest(val url: String)

/** Response of POST /documents/capture. */
@Serializable
data class LinkCaptureResult(
    val documentId: String,
    val jobId: String? = null,
    val status: String? = null,
    /** Not sent by the API today; honoured if it starts to. */
    val duplicate: Boolean = false,
)

@Serializable
data class Transcript(val text: String, val durationSeconds: Int? = null)

@Serializable
data class PhotoDescription(val text: String)

/**
 * A promise Breno is tracking (GET /commitments) — the full list, unlike the
 * briefing's "due soon" slice.
 *
 * The Go API tags these fields plain camelCase (`dueAt`, `artifactID`,
 * `artifactTitle`), not snake_case. ApiClient's SnakeCase naming strategy
 * transforms @SerialName values too (verified: it does not exempt them), so
 * @SerialName can't pin a literal key here — @JsonNames can, since it's used
 * as-is for decoding regardless of the naming strategy. This endpoint is
 * GET-only, so decode-only names are enough.
 */
@Serializable
data class Commitment(
    val id: String,
    val text: String,
    @JsonNames("dueAt") val dueAt: String? = null,
    val status: String = "pending", // pending | resurfaced | done
    @JsonNames("artifactID") val artifactId: String? = null,
    @JsonNames("artifactTitle") val artifactTitle: String? = null,
) {
    val due: OffsetDateTime? get() = dueAt?.let { parseApiDate(it) }
}

@Serializable
data class UpdateCommitmentRequest(val status: String? = null, val due: String? = null)

/**
 * One entry in the approvals inbox (/approvals): a connector action or a
 * workflow step waiting for someone with authority.
 */
@Serializable
data class ApprovalItem(
    val id: String,
    val subjectType: String,
    val subjectId: String,
    val title: String,
    /** low | medium | high | critical */
    val risk: String,
    val requestedBy: String? = null,
    /** user | agent | workflow */
    val requestedByKind: String = "user",
    val agentVersion: Int? = null,
    val reason: String = "",
    val payload: JsonElement? = null,
    val approverRoles: List<String> = emptyList(),
    val requesterMayApprove: Boolean = false,
    val status: String,
    val expiresAt: String,
    val createdAt: String,
    /** Whether the signed-in member may approve or reject it. */
    val canDecide: Boolean = false,
) {
    /** "Agent · v2", "Workflow", "You", "A teammate". */
    fun requesterLabel(me: String?): String = when (requestedByKind) {
        "agent" -> "Agent" + (agentVersion?.let { " · v$it" } ?: "")
        "workflow" -> "Workflow"
        else -> if (requestedBy != null && requestedBy == me) "You" else "A teammate"
    }

    /** Who may decide, for people who can't. */
    val whoCanDecide: String
        get() {
            val roles = approverRoles.joinToString(" or ") { it + "s" }
            return when {
                requesterMayApprove && roles.isNotEmpty() -> "The requester or workspace $roles can decide this."
                requesterMayApprove -> "The person who requested it can decide this."
                else -> "Workspace $roles can decide this."
            }
        }

    /** Top-level payload fields, sorted for stable display. */
    val fields: List<Pair<String, String>>
        get() = when (val p = payload) {
            null, JsonNull -> emptyList()
            is JsonObject -> p.keys.sorted().map { it to display(p.getValue(it)) }
            else -> listOf("value" to display(p))
        }
}

/** Response of POST /approvals/{id}/approve|reject. */
@Serializable
data class DecisionResult(
    /** Set when the decision was recorded but applying it failed (nothing was sent). */
    val subjectError: String? = null,
)

@Serializable
data class DecisionNote(val note: String)

/** Renders arbitrary JSON (action payloads) as readable text. */
fun display(e: JsonElement): String = when (e) {
    JsonNull -> "—"
    is JsonPrimitive -> when {
        e.isString -> e.content
        e.booleanOrNull != null -> if (e.booleanOrNull == true) "yes" else "no"
        else -> e.doubleOrNull?.let { if (it % 1.0 == 0.0) it.toLong().toString() else it.toString() } ?: e.content
    }
    is JsonArray -> e.joinToString(", ") { display(it) }
    is JsonObject -> e.keys.sorted().joinToString("\n") { "$it: ${display(e.getValue(it))}" }
}

/** Go emits RFC 3339 with up to nanosecond precision; java.time handles it. */
fun parseApiDate(raw: String): OffsetDateTime? = runCatching { OffsetDateTime.parse(raw) }.getOrNull()
