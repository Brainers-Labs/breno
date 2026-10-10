import SwiftUI

/// Who you are, which workspace you're in, and switching between them.
/// Workspace administration lives on the web (the control plane).
struct YouView: View {
    @Environment(AppModel.self) private var model
    @State private var switching: String?
    @State private var error: String?

    var body: some View {
        NavigationStack {
            List {
                if let p = model.profile {
                    Section {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(p.name.isEmpty ? p.email : p.name).font(.headline)
                            Text(p.email).font(.subheadline).foregroundStyle(Theme.textSecondary)
                        }
                    }
                }
                Section("Workspaces") {
                    ForEach(model.workspaces) { ws in
                        Button {
                            Task { await switchTo(ws) }
                        } label: {
                            HStack {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(ws.name).foregroundStyle(Theme.textPrimary)
                                    Text("\(ws.role.capitalized) · \(ws.sizeLabel) · \(ws.plan.capitalized)")
                                        .font(.caption).foregroundStyle(Theme.textSecondary)
                                }
                                Spacer()
                                if switching == ws.id { ProgressView() }
                                else if ws.isActive { Image(systemName: "checkmark").foregroundStyle(Theme.action) }
                            }
                        }
                        .disabled(switching != nil)
                    }
                    if let error { Text(error).font(.footnote).foregroundStyle(.red) }
                }
                Section {
                    Text("Invite people, connect tools and manage roles from Breno on the web.")
                        .font(.footnote).foregroundStyle(Theme.textSecondary)
                }
                Section {
                    Button("Sign out", role: .destructive) { Task { await model.signOut() } }
                }
            }
            .scrollContentBackground(.hidden)
            .background(Theme.canvas.ignoresSafeArea())
            .navigationTitle("You")
            .navigationBarTitleDisplayMode(.inline)
        }
    }

    private func switchTo(_ ws: WorkspaceSummary) async {
        guard !ws.isActive else { return }
        switching = ws.id
        defer { switching = nil }
        do {
            try await model.switchWorkspace(to: ws.id)
            error = nil
        } catch {
            model.handle(error)
            self.error = (error as? LocalizedError)?.errorDescription ?? "Couldn't switch workspace."
        }
    }
}
