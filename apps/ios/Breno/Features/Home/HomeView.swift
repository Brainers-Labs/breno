import SwiftUI

/// Today at a glance: greeting, schedule, what you promised, recent decisions,
/// and anything waiting for your approval — all from the API, never filler.
struct HomeView: View {
    @Environment(AppModel.self) private var model
    let openApprovals: () -> Void

    @State private var briefing: Briefing?
    @State private var pendingApprovals = 0
    @State private var loading = true
    @State private var error: String?

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    header
                    if loading && briefing == nil {
                        StatusView(kind: .loading)
                    } else if let error, briefing == nil {
                        StatusView(kind: .error(error)) { Task { await load(force: false) } }
                    } else {
                        if pendingApprovals > 0 { approvalsCard }
                        if let b = briefing { briefingCards(b) }
                    }
                }
                .padding(16)
            }
            .background(Theme.canvas.ignoresSafeArea())
            .refreshable { await load(force: true) }
            .task { await load(force: false) }
            .navigationTitle(model.activeWorkspace?.name ?? "Home")
            .navigationBarTitleDisplayMode(.inline)
        }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(briefing?.greeting ?? "Hello\(model.profile.map { ", \($0.name.split(separator: " ").first ?? "")" } ?? "")")
                .font(.title2.weight(.bold))
                .foregroundStyle(Theme.textPrimary)
            if let summary = briefing?.executiveSummary, !summary.isEmpty {
                Text(summary).foregroundStyle(Theme.textSecondary)
            }
        }
    }

    private var approvalsCard: some View {
        Button(action: openApprovals) {
            Card {
                HStack {
                    Image(systemName: "checkmark.seal.fill").foregroundStyle(Theme.action)
                    Text(pendingApprovals == 1 ? "1 action needs your approval" : "\(pendingApprovals) actions need your approval")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Spacer()
                    Image(systemName: "chevron.right").foregroundStyle(Theme.textSecondary)
                }
            }
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private func briefingCards(_ b: Briefing) -> some View {
        let schedule = b.schedule ?? []
        let obligations = b.obligations ?? []
        let decisions = b.recentDecisions ?? []

        // The summary already says the day is clear when there is one.
        if schedule.isEmpty && obligations.isEmpty && decisions.isEmpty && (b.executiveSummary ?? "").isEmpty {
            StatusView(kind: .empty("A clear day", "Nothing scheduled or promised yet. Capture something and Breno will keep track of it."))
        }
        if !schedule.isEmpty {
            Card {
                SectionTitle("Schedule")
                ForEach(schedule) { e in
                    HStack(alignment: .firstTextBaseline) {
                        Text(e.startTime, style: .time).font(.subheadline.monospacedDigit()).foregroundStyle(Theme.textSecondary)
                        Text(e.title).foregroundStyle(Theme.textPrimary)
                    }
                }
            }
        }
        if !obligations.isEmpty {
            Card {
                NavigationLink(destination: CommitmentsView()) {
                    HStack {
                        SectionTitle("You promised")
                        Spacer()
                        Text("See all").font(.caption.weight(.semibold)).foregroundStyle(Theme.action)
                        Image(systemName: "chevron.right").font(.caption).foregroundStyle(Theme.textSecondary)
                    }
                }
                .buttonStyle(.plain)
                ForEach(obligations) { o in
                    HStack(alignment: .top) {
                        Circle().fill(o.overdue ? Color.red : Theme.intelligence).frame(width: 8, height: 8).padding(.top, 6)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(o.text).foregroundStyle(Theme.textPrimary)
                            if o.overdue { Text("Overdue").font(.caption).foregroundStyle(.red) }
                        }
                    }
                }
            }
        } else {
            // Nothing due soon, but the full list (including done ones) is
            // still worth a discoverable way in.
            NavigationLink(destination: CommitmentsView()) {
                Card {
                    HStack {
                        Text("Commitments").font(.subheadline.weight(.semibold)).foregroundStyle(Theme.textPrimary)
                        Spacer()
                        Image(systemName: "chevron.right").foregroundStyle(Theme.textSecondary)
                    }
                }
            }
            .buttonStyle(.plain)
        }
        if !decisions.isEmpty {
            Card {
                SectionTitle("Recent decisions")
                ForEach(decisions, id: \.self) { d in Text(d).foregroundStyle(Theme.textPrimary) }
            }
        }
    }

    private func load(force: Bool) async {
        loading = true
        defer { loading = false }
        do {
            async let approvals: [ApprovalItem] = model.api.get("approvals?status=pending")
            briefing = force
                ? try await model.api.post("assistant/briefing/refresh")
                : try await model.api.get("assistant/briefing/today")
            pendingApprovals = ((try? await approvals) ?? []).filter(\.canDecide).count
            error = nil
        } catch {
            model.handle(error)
            self.error = (error as? LocalizedError)?.errorDescription ?? "Couldn't load today."
        }
    }
}

struct SectionTitle: View {
    let text: String
    init(_ text: String) { self.text = text }
    var body: some View {
        Text(text.uppercased()).font(.caption.weight(.bold)).tracking(0.8).foregroundStyle(Theme.textSecondary)
    }
}
