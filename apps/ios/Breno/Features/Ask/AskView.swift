import SwiftUI

/// Ask Breno: questions answered from this workspace's knowledge and your
/// memory, with the evidence behind every answer one tap away.
struct AskView: View {
    @Environment(AppModel.self) private var model

    struct Turn: Identifiable {
        let id = UUID()
        let question: String
        var streamingText = ""
        var answer: Answer?
        var error: String?
    }

    @State private var turns: [Turn] = []
    @State private var draft = ""
    @State private var asking = false
    /// One thread per session of asking; the API groups turns by this id.
    @State private var conversationId = UUID().uuidString
    @State private var notice: String?
    @FocusState private var typing: Bool

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                ScrollViewReader { proxy in
                    ScrollView {
                        LazyVStack(alignment: .leading, spacing: 16) {
                            if turns.isEmpty {
                                StatusView(kind: .empty("Ask anything", "“What did we decide about pricing?” · “What did Ahmed agree to?” Answers come with their sources."))
                            }
                            ForEach(turns) { turn in
                                TurnView(turn: turn).id(turn.id)
                            }
                        }
                        .padding(16)
                    }
                    .onChange(of: turns.count) { _, _ in
                        if let last = turns.last { withAnimation { proxy.scrollTo(last.id, anchor: .bottom) } }
                    }
                }
                if let notice {
                    Text(notice).font(.footnote).foregroundStyle(Theme.textSecondary).padding(.horizontal, 16)
                }
                composer
            }
            .scrollDismissesKeyboard(.interactively)
            .background(Theme.canvas.ignoresSafeArea())
            .navigationTitle("Ask")
            .navigationBarTitleDisplayMode(.inline)
        }
    }

    private var composer: some View {
        HStack(spacing: 10) {
            TextField("Ask Breno…", text: $draft, axis: .vertical)
                .lineLimit(1...4)
                .accessibilityIdentifier("ask.input")
                .focused($typing)
                .fieldStyle()
                .onSubmit { Task { await ask() } }
            MicButton(onText: { text in draft = text; notice = nil }, onError: { notice = $0 })
            Button {
                Task { await ask() }
            } label: {
                Image(systemName: "arrow.up").font(.body.weight(.bold)).foregroundStyle(.white)
                    .frame(width: 44, height: 44).background(Theme.action, in: Circle())
            }
            .disabled(asking || draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            .accessibilityLabel("Send")
        }
        .padding(12)
        .background(Theme.canvas)
    }

    private func ask() async {
        let question = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !question.isEmpty, !asking else { return }
        draft = ""
        typing = false // make room for the answer
        asking = true
        turns.append(Turn(question: question))
        let index = turns.count - 1
        defer { asking = false }
        do {
            let answer = try await model.api.askStream(question: question, conversationId: conversationId) { chunk in
                turns[index].streamingText += chunk
            }
            turns[index].answer = answer
        } catch {
            // Streaming can fail for reasons that have nothing to do with
            // whether Breno can answer — the flag off, a proxy hiccup, a
            // stream that dropped mid-generation. Recover with the blocking
            // path exactly like the web client does, rather than surfacing a
            // transport error for what the server may answer just fine.
            do {
                let answer: Answer = try await model.api.post("search/ask", json: AskRequest(question: question, conversationId: conversationId))
                turns[index].answer = answer
            } catch {
                model.handle(error)
                turns[index].error = (error as? LocalizedError)?.errorDescription ?? "Couldn't get an answer."
            }
        }
    }
}

private struct TurnView: View {
    let turn: AskView.Turn
    @State private var showSources = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(turn.question)
                .padding(12)
                .background(Theme.surfaceSubtle, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                .frame(maxWidth: .infinity, alignment: .trailing)
                .foregroundStyle(Theme.textPrimary)

            if let answer = turn.answer {
                Card {
                    Text(.init(answer.answer)).foregroundStyle(Theme.textPrimary)
                    HStack(spacing: 12) {
                        Label("\(Int(answer.confidence * 100))% confident", systemImage: "gauge.with.dots.needle.50percent")
                        if answer.insufficientEvidence == true {
                            Label("Limited evidence", systemImage: "exclamationmark.circle")
                        }
                    }
                    .font(.caption)
                    .foregroundStyle(Theme.textSecondary)
                    if let context = answer.context, !context.isEmpty {
                        RememberedView(context: context)
                    }
                    let sources = answer.evidence ?? []
                    if !sources.isEmpty {
                        DisclosureGroup("Why Breno knows this · \(sources.count) source\(sources.count == 1 ? "" : "s")", isExpanded: $showSources) {
                            VStack(alignment: .leading, spacing: 10) {
                                ForEach(sources) { s in
                                    Text(s.text).font(.footnote).foregroundStyle(Theme.textSecondary).lineLimit(5)
                                }
                            }
                            .padding(.top, 6)
                        }
                        .font(.footnote.weight(.semibold))
                        .tint(Theme.action)
                    }
                }
            } else if let error = turn.error {
                Text(error).font(.footnote).foregroundStyle(.red)
            } else if !turn.streamingText.isEmpty {
                Card {
                    Text(turn.streamingText).foregroundStyle(Theme.textPrimary)
                }
            } else {
                HStack(spacing: 8) {
                    ProgressView()
                    Text("Thinking…").font(.footnote).foregroundStyle(Theme.textSecondary)
                }
            }
        }
    }
}

/// What Breno remembered for an answer: decisions and facts with when they
/// were true.
private struct RememberedView: View {
    let context: AnswerContext
    @State private var open = false

    private func day(_ d: Date) -> String { d.formatted(date: .abbreviated, time: .omitted) }

    private func validity(_ f: AnswerContext.Fact) -> String {
        if let until = f.validUntil { return "true \(day(f.validFrom)) – \(day(until))" }
        return "true since \(day(f.validFrom))"
    }

    var body: some View {
        let decisions = context.decisions ?? []
        let facts = context.shownFacts
        let changes = context.changes ?? []
        let later = context.laterVersions ?? []
        DisclosureGroup(isExpanded: $open) {
            VStack(alignment: .leading, spacing: 8) {
                ForEach(decisions) { d in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(d.name).font(.footnote.weight(.semibold)).foregroundStyle(Theme.textPrimary)
                        Text("Decided \(day(d.decidedAt))\(d.sourceType == "meeting" ? " in a meeting" : "")")
                            .font(.caption).foregroundStyle(Theme.textSecondary)
                        Text(d.rationale.map { "Why: \($0)" } ?? "No rationale was recorded.")
                            .font(.footnote).foregroundStyle(Theme.textSecondary)
                    }
                }
                ForEach(facts) { f in
                    HStack(alignment: .top, spacing: 4) {
                        if f.private { Image(systemName: "lock.fill").font(.caption2).foregroundStyle(Theme.textSecondary) }
                        Text("\(f.text) · \(f.kind == "correction" ? "your correction" : validity(f))")
                            .font(.footnote).foregroundStyle(Theme.textSecondary)
                    }
                }
                ForEach(later) { f in
                    Text("Changed later: \(f.text) · \(validity(f))").font(.footnote).foregroundStyle(Theme.textSecondary)
                }
                ForEach(Array(changes.enumerated()), id: \.offset) { _, c in
                    Text(c.kind == "replaced" && c.previous != nil
                         ? "“\(c.fact.text)” replaced “\(c.previous!.text)” on \(day(c.fact.validFrom))"
                         : c.kind == "ended" ? "“\(c.fact.text)” stopped being true"
                         : "New: “\(c.fact.text)” on \(day(c.fact.validFrom))")
                        .font(.footnote).foregroundStyle(Theme.textSecondary)
                }
            }
            .padding(.top, 6)
        } label: {
            Label(label(decisions: decisions.count, facts: facts.count, changes: changes.count), systemImage: "brain")
        }
        .font(.footnote.weight(.semibold))
        .tint(Theme.action)
        .accessibilityIdentifier("ask.remembered")
    }

    private func label(decisions: Int, facts: Int, changes: Int) -> String {
        var parts: [String] = []
        if decisions > 0 { parts.append("\(decisions) decision\(decisions == 1 ? "" : "s")") }
        if facts > 0 { parts.append("\(facts) remembered fact\(facts == 1 ? "" : "s")") }
        if changes > 0 { parts.append("\(changes) change\(changes == 1 ? "" : "s")") }
        var s = "Based on " + parts.joined(separator: ", ")
        if context.intent.kind == "as_of", let at = context.intent.asOf { s += " · as of \(day(at))" }
        return s
    }
}
