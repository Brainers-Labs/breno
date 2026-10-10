import SwiftUI

/// Everything you've promised (GET /commitments) — not just what's due soon,
/// which the Home briefing already covers. Mark done, or snooze to a later
/// date; both are real server actions, not local-only checkmarks.
struct CommitmentsView: View {
    @Environment(AppModel.self) private var model
    @State private var items: [Commitment] = []
    @State private var loading = true
    @State private var error: String?
    @State private var busyID: String?
    @State private var snoozing: Commitment?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                if loading && items.isEmpty {
                    StatusView(kind: .loading)
                } else if let error, items.isEmpty {
                    StatusView(kind: .error(error)) { Task { await load() } }
                } else if open.isEmpty && done.isEmpty {
                    StatusView(kind: .empty("Nothing yet", "What you promise — in a message, a meeting or a capture — shows up here."))
                } else {
                    if !open.isEmpty {
                        Card {
                            SectionTitle("Open")
                            ForEach(open) { row($0) }
                        }
                    }
                    if !done.isEmpty {
                        Card {
                            SectionTitle("Done")
                            ForEach(done) { row($0) }
                        }
                    }
                }
            }
            .padding(16)
        }
        .background(Theme.canvas.ignoresSafeArea())
        .refreshable { await load() }
        .task { await load() }
        .navigationTitle("Commitments")
        .navigationBarTitleDisplayMode(.inline)
        .sheet(item: $snoozing) { c in
            SnoozeSheet(commitment: c) { newDue in
                snoozing = nil
                Task { await update(c, status: nil, due: newDue) }
            }
        }
    }

    private var open: [Commitment] { items.filter { $0.status != "done" } }
    private var done: [Commitment] { items.filter { $0.status == "done" } }

    @ViewBuilder
    private func row(_ c: Commitment) -> some View {
        HStack(alignment: .top, spacing: 10) {
            let overdue = c.status != "done" && (c.dueAt.map { $0 < Date() } ?? false)
            Circle().fill(c.status == "done" ? Theme.intelligence : (overdue ? .red : Theme.surfaceSubtle))
                .frame(width: 8, height: 8).padding(.top, 6)
            VStack(alignment: .leading, spacing: 2) {
                Text(c.text)
                    .foregroundStyle(Theme.textPrimary)
                    .strikethrough(c.status == "done")
                if let due = c.dueAt, c.status != "done" {
                    Text(overdue ? "Overdue — was due \(due.formatted(.relative(presentation: .named)))" : "Due \(due.formatted(.relative(presentation: .named)))")
                        .font(.caption).foregroundStyle(overdue ? .red : Theme.textSecondary)
                }
            }
            Spacer()
            if busyID == c.id {
                ProgressView().controlSize(.small)
            } else if c.status != "done" {
                HStack(spacing: 14) {
                    Button { snoozing = c } label: {
                        Image(systemName: "clock").foregroundStyle(Theme.textSecondary)
                    }
                    .accessibilityLabel("Snooze")
                    Button { Task { await update(c, status: "done", due: nil) } } label: {
                        Image(systemName: "checkmark.circle").foregroundStyle(Theme.action)
                    }
                    .accessibilityLabel("Mark done")
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.vertical, 4)
    }

    private func load() async {
        loading = true
        defer { loading = false }
        do {
            items = try await model.api.get("commitments")
            error = nil
        } catch {
            model.handle(error)
            self.error = (error as? LocalizedError)?.errorDescription ?? "Couldn't load your commitments."
        }
    }

    private func update(_ c: Commitment, status: String?, due: Date?) async {
        busyID = c.id
        defer { busyID = nil }
        struct Result: Decodable {}
        do {
            let _: Result = try await model.api.patch("commitments/\(c.id)/status", json: UpdateCommitmentRequest(status: status, due: due))
            await load()
        } catch {
            model.handle(error)
        }
    }
}

/// A short list of snooze options rather than a full date picker, matching
/// how little chrome the rest of the app has.
private struct SnoozeSheet: View {
    @Environment(\.dismiss) private var dismiss
    let commitment: Commitment
    let onPick: (Date) -> Void

    private var options: [(String, Date)] {
        let cal = Calendar.current
        let now = Date()
        return [
            ("Later today", cal.date(byAdding: .hour, value: 3, to: now) ?? now),
            ("Tomorrow morning", cal.date(bySettingHour: 9, minute: 0, second: 0, of: cal.date(byAdding: .day, value: 1, to: now) ?? now) ?? now),
            ("Next week", cal.date(byAdding: .day, value: 7, to: now) ?? now),
        ]
    }

    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: 0) {
                Text(commitment.text).font(.subheadline).foregroundStyle(Theme.textSecondary).padding(16)
                ForEach(options, id: \.0) { label, date in
                    Button { onPick(date) } label: {
                        HStack {
                            Text(label).foregroundStyle(Theme.textPrimary)
                            Spacer()
                            Text(date.formatted(.relative(presentation: .named))).foregroundStyle(Theme.textSecondary)
                        }
                        .padding(16)
                    }
                    Divider()
                }
                Spacer()
            }
            .navigationTitle("Snooze until…")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } } }
        }
        .presentationDetents([.medium])
    }
}
