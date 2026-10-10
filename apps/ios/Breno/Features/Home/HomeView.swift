import SwiftUI

/// Your knowledge at a glance: a way to add to it and what was added most
/// recently — all from the API, never filler.
///
/// The old briefing/approvals/commitments cards are hidden for the MVP
/// (ApprovalsView and CommitmentsView stay in the codebase, unreferenced).
struct HomeView: View {
    @Environment(AppModel.self) private var model
    let openCapture: () -> Void

    @State private var recent: [DocumentSummary]?
    @State private var loading = true
    @State private var error: String?

    static let recentLimit = 5

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    header
                    captureCard
                    recentSection
                }
                .padding(16)
            }
            .background(Theme.canvas.ignoresSafeArea())
            .refreshable { await load() }
            .task { await load() }
            .navigationTitle(model.activeWorkspace?.name ?? "Home")
            .navigationBarTitleDisplayMode(.inline)
        }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("Hello\(model.profile.map { ", \($0.name.split(separator: " ").first ?? "")" } ?? "")")
                .font(.title2.weight(.bold))
                .foregroundStyle(Theme.textPrimary)
            Text("Your knowledge stays with you.").foregroundStyle(Theme.textSecondary)
        }
    }

    private var captureCard: some View {
        Card {
            SectionTitle("Quick capture")
            Text("A note, a voice memo, a photo or a link — it goes straight into your knowledge.")
                .font(.subheadline)
                .foregroundStyle(Theme.textSecondary)
            HStack(spacing: 10) {
                quickButton("Note", "square.and.pencil")
                quickButton("Voice", "mic.fill")
                quickButton("Photo", "camera.fill")
                quickButton("Link", "link")
            }
            .disabled(model.isReadOnly)
        }
    }

    private func quickButton(_ label: String, _ icon: String) -> some View {
        Button(action: openCapture) {
            VStack(spacing: 6) {
                Image(systemName: icon).foregroundStyle(Theme.action)
                Text(label).font(.caption.weight(.semibold)).foregroundStyle(Theme.textPrimary)
            }
            .frame(maxWidth: .infinity, minHeight: 56)
            .background(Theme.surfaceSubtle, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Capture a \(label.lowercased())")
    }

    @ViewBuilder
    private var recentSection: some View {
        if loading && recent == nil {
            StatusView(kind: .loading)
        } else if let error, recent == nil {
            StatusView(kind: .error(error)) { Task { await load() } }
        } else if let recent, recent.isEmpty {
            StatusView(kind: .empty("Nothing here yet", "Capture a note, voice memo, photo or link and it will show up here."))
        } else if let recent {
            Card {
                SectionTitle("Recently added")
                ForEach(recent) { doc in
                    HStack(alignment: .firstTextBaseline) {
                        Image(systemName: "doc.text").foregroundStyle(Theme.textSecondary)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(doc.title).foregroundStyle(Theme.textPrimary).lineLimit(2)
                            Text(subtitle(doc)).font(.caption)
                                .foregroundStyle(doc.isFailed ? .red : Theme.textSecondary)
                        }
                        Spacer(minLength: 0)
                        if !doc.isReady && !doc.isFailed {
                            Circle().fill(Theme.intelligence).frame(width: 8, height: 8)
                                .accessibilityLabel("Processing")
                        }
                    }
                }
            }
        }
    }

    private func subtitle(_ doc: DocumentSummary) -> String {
        let when = doc.createdAt.formatted(.relative(presentation: .named))
        if doc.isFailed { return "\(when) · Couldn't process" }
        if !doc.isReady { return "\(when) · Processing" }
        return when
    }

    private func load() async {
        loading = true
        defer { loading = false }
        do {
            recent = try await model.api.get("documents?limit=\(Self.recentLimit)")
            error = nil
        } catch {
            model.handle(error)
            self.error = (error as? LocalizedError)?.errorDescription ?? "Couldn't load your knowledge."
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
