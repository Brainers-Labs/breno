import SwiftUI

/// The approvals inbox: actions people or agents prepared and workflow steps
/// waiting for someone with authority. Nothing runs until it's approved here
/// (or on the web).
struct ApprovalsView: View {
    @Environment(AppModel.self) private var model
    @State private var items: [ApprovalItem] = []
    @State private var loading = true
    @State private var error: String?
    @State private var notice: String?
    @State private var selected: ApprovalItem?

    var body: some View {
        NavigationStack {
            List {
                if let notice {
                    Text(notice).font(.footnote).foregroundStyle(Theme.textSecondary).listRowBackground(Color.clear)
                }
                if loading && items.isEmpty {
                    StatusView(kind: .loading).listRowBackground(Color.clear)
                } else if let error, items.isEmpty {
                    StatusView(kind: .error(error)) { Task { await load() } }.listRowBackground(Color.clear)
                } else if items.isEmpty {
                    StatusView(kind: .empty("Nothing waiting", "When Breno or an agent prepares a message, an issue or a workflow step, it waits here for your go-ahead."))
                        .listRowBackground(Color.clear)
                } else {
                    ForEach(items) { item in
                        Button { selected = item } label: { ApprovalRow(item: item, me: model.profile?.id) }
                            .listRowBackground(Theme.surface)
                    }
                }
            }
            .scrollContentBackground(.hidden)
            .background(Theme.canvas.ignoresSafeArea())
            .refreshable { await load() }
            .task { await load() }
            .navigationTitle("Approvals")
            .navigationBarTitleDisplayMode(.inline)
            .sheet(item: $selected) { item in
                ApprovalDetail(item: item) { message in
                    notice = message
                    await load()
                }
            }
        }
    }

    private func load() async {
        loading = true
        defer { loading = false }
        do {
            items = try await model.api.get("approvals?status=pending")
            error = nil
        } catch {
            model.handle(error)
            self.error = (error as? LocalizedError)?.errorDescription ?? "Couldn't load approvals."
        }
    }
}

struct RiskBadge: View {
    let risk: String
    var body: some View {
        Text("\(risk) risk".uppercased())
            .font(.caption2.weight(.bold))
            .padding(.horizontal, 8).padding(.vertical, 3)
            .foregroundStyle(risk == "low" ? Theme.textSecondary : (risk == "medium" ? Color.orange : Color.red))
            .overlay(Capsule().stroke(Theme.border))
    }
}

private struct ApprovalRow: View {
    let item: ApprovalItem
    let me: String?
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(item.title).font(.body.weight(.semibold)).foregroundStyle(Theme.textPrimary)
                Spacer()
                RiskBadge(risk: item.risk)
            }
            HStack(spacing: 6) {
                Text(item.requesterLabel(me: me))
                Text("·")
                Text("expires \(item.expiresAt, style: .relative)")
            }
            .font(.caption)
            .foregroundStyle(Theme.textSecondary)
        }
        .padding(.vertical, 4)
    }
}

private struct ApprovalDetail: View {
    @Environment(AppModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    let item: ApprovalItem
    let onDone: (String) async -> Void
    @State private var busy = false
    @State private var note = ""
    @State private var error: String?

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    HStack(alignment: .top) {
                        Text(item.title).font(.title3.weight(.bold)).foregroundStyle(Theme.textPrimary)
                        Spacer()
                        RiskBadge(risk: item.risk)
                    }
                    Text("\(item.requesterLabel(me: model.profile?.id)) · expires \(item.expiresAt, style: .relative)")
                        .font(.footnote).foregroundStyle(Theme.textSecondary)
                    if !item.reason.isEmpty {
                        Text(item.reason).foregroundStyle(Theme.textPrimary)
                    }
                    Card {
                        SectionTitle(item.subjectType == "workflow_step" ? "What the workflow continues with" : "Exactly what will be sent")
                        ForEach(item.payload?.fields ?? [], id: \.0) { key, value in
                            VStack(alignment: .leading, spacing: 2) {
                                Text(key.replacingOccurrences(of: "_", with: " ").capitalized).font(.caption).foregroundStyle(Theme.textSecondary)
                                Text(value).foregroundStyle(Theme.textPrimary)
                            }
                        }
                    }
                    if let error { Text(error).font(.footnote).foregroundStyle(.red) }
                    if item.canDecide && !model.isReadOnly {
                        TextField("Add a note (optional)", text: $note).fieldStyle()
                        Button {
                            Task { await decide(approve: true) }
                        } label: {
                            if busy { ProgressView().tint(.white) } else { Text(item.subjectType == "action" ? "Approve & send" : "Approve") }
                        }
                        .buttonStyle(PrimaryButtonStyle())
                        .disabled(busy)
                        Button("Reject", role: .destructive) { Task { await decide(approve: false) } }
                            .frame(maxWidth: .infinity)
                            .disabled(busy)
                    } else {
                        Text(item.whoCanDecide).font(.footnote).foregroundStyle(Theme.textSecondary)
                    }
                }
                .padding(16)
            }
            .background(Theme.canvas.ignoresSafeArea())
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Close") { dismiss() } } }
        }
        .presentationDetents([.medium, .large])
    }

    private func decide(approve: Bool) async {
        busy = true
        defer { busy = false }
        struct Note: Encodable { let note: String }
        do {
            let result: DecisionResult = try await model.api.post("approvals/\(item.id)/\(approve ? "approve" : "reject")", json: Note(note: note))
            var message = approve ? "Approved: \(item.title)" : "Rejected: \(item.title)"
            if let subjectError = result.subjectError {
                message = "Approved, but \(subjectError)"
            } else if approve && item.subjectType == "action" && item.requestedByKind == "user" && item.requestedBy == model.profile?.id {
                // A person's own action runs when they send it; an agent's runs
                // as soon as it's approved.
                struct Ignored: Decodable {}
                let _: Ignored = try await model.api.post("actions/\(item.subjectId)/execute")
                message = "Sent: \(item.title)"
            }
            await onDone(message)
            dismiss()
        } catch {
            model.handle(error)
            self.error = (error as? LocalizedError)?.errorDescription ?? "That didn't go through."
        }
    }
}
