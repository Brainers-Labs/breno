import Foundation

/// Turns a mobile capture (typed text, a voice transcript, a photo's
/// description, or a link) into a knowledge item, so it shows up in the
/// Knowledge library next to everything else the workspace keeps.
///
/// - A lone http(s) link goes to `POST documents/capture`, where Breno fetches
///   and reads the page.
/// - Anything else is uploaded as a Markdown note to `POST documents/upload`.
///   The body is exactly the captured text, so capturing the same note twice
///   is caught by the server's content-hash dedupe.
enum KnowledgeCapture {
    enum Outcome: Equatable {
        case added
        case linkQueued
        case duplicate
        case reprocessed

        var message: String {
            switch self {
            case .added: return "Added to your knowledge."
            case .linkQueued: return "Link saved — Breno is reading it now."
            case .duplicate: return "Already in your knowledge."
            case .reprocessed: return "Already in your knowledge — Breno is processing it again."
            }
        }
    }

    /// The link to capture when the whole text is a single http(s) URL.
    static func link(in text: String) -> URL? {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, trimmed.rangeOfCharacter(from: .whitespacesAndNewlines) == nil,
              let url = URL(string: trimmed),
              let scheme = url.scheme?.lowercased(), scheme == "http" || scheme == "https",
              let host = url.host, !host.isEmpty else { return nil }
        return url
    }

    /// A filename the upload validator accepts (letters, digits, space, "-",
    /// "_" and one ".md"); the server turns it into the item's title. Taken
    /// from the note's first line, else "Note <date> <time>".
    static func noteFilename(for text: String, now: Date = Date()) -> String {
        let firstLine = text
            .split(whereSeparator: \.isNewline)
            .map { $0.trimmingCharacters(in: .whitespaces) }
            .first { !$0.isEmpty } ?? ""
        var cleaned = ""
        for ch in firstLine.drop(while: { $0 == "#" }) {
            if ch == "'" || ch == "\u{2019}" { continue } // "Ahmed's" → "Ahmeds", not "Ahmed s"
            let keep = ch.isASCII && (ch.isLetter || ch.isNumber || ch == "-" || ch == "_")
            cleaned.append(keep ? ch : " ")
        }
        var title = cleaned.split(separator: " ").joined(separator: " ")
        if title.count > 60 {
            title = String(title.prefix(60))
            if let space = title.lastIndex(of: " ") { title = String(title[..<space]) }
        }
        title = title.trimmingCharacters(in: CharacterSet(charactersIn: " -_"))
        if title.isEmpty {
            let f = DateFormatter()
            f.locale = Locale(identifier: "en_US_POSIX")
            f.dateFormat = "yyyy-MM-dd HHmm"
            title = "Note \(f.string(from: now))"
        }
        return title + ".md"
    }

    /// The note's bytes: the text itself (no timestamp, so dedupe works),
    /// padded to the 4 bytes the server needs to sniff a file type.
    static func noteBody(_ text: String) -> Data {
        var body = text.trimmingCharacters(in: .whitespacesAndNewlines) + "\n"
        while body.utf8.count < 4 { body += "\n" }
        return Data(body.utf8)
    }

    static func save(_ text: String, using api: APIClient, now: Date = Date()) async throws -> Outcome {
        if let url = link(in: text) {
            let r: LinkCaptureResult = try await api.post("documents/capture", json: LinkCaptureRequest(url: url.absoluteString))
            return r.duplicate == true ? .duplicate : .linkQueued
        }
        let r: UploadResult = try await api.upload(
            "documents/upload", data: noteBody(text), filename: noteFilename(for: text, now: now), mimeType: "text/markdown")
        if r.reprocessed == true { return .reprocessed }
        return r.duplicate == true ? .duplicate : .added
    }
}
