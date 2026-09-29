import SwiftUI

/// Hear something → capture it → Breno remembers. Text, voice or a photo;
/// private to you unless you choose to share it with the workspace.
struct CaptureView: View {
    @Environment(AppModel.self) private var model
    @State private var text = ""
    @State private var share = false
    @State private var saving = false
    @State private var status: String?
    @State private var failed = false
    @FocusState private var editing: Bool

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    Text("Tell Breno something worth remembering — a decision, a promise, a fact.")
                        .foregroundStyle(Theme.textSecondary)

                    ZStack(alignment: .topLeading) {
                        if text.isEmpty {
                            Text("“Ahmed agreed the API deadline is October 12.”")
                                .foregroundStyle(Theme.textSecondary.opacity(0.7))
                                .padding(.horizontal, 18).padding(.vertical, 16)
                        }
                        TextEditor(text: $text)
                            .focused($editing)
                            .accessibilityIdentifier("capture.input")
                            .scrollContentBackground(.hidden)
                            .padding(10)
                            .frame(minHeight: 160)
                    }
                    .background(Theme.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 18, style: .continuous).stroke(Theme.border))

                    HStack {
                        MicButton(onText: { spoken in
                            text = text.isEmpty ? spoken : text + " " + spoken
                            status = nil
                        }, onError: { status = $0; failed = true })
                        Text("Hold to speak").font(.footnote).foregroundStyle(Theme.textSecondary)
                        Spacer()
                        PhotoButton(onText: { read in
                            text = text.isEmpty ? read : text + "\n\n" + read
                            status = nil
                        }, onError: { status = $0; failed = true })
                    }

                    Toggle("Share with everyone in \(model.activeWorkspace?.name ?? "this workspace")", isOn: $share)
                        .font(.subheadline)
                        .tint(Theme.action)

                    if model.isReadOnly {
                        Text("You have view-only access to this workspace, so you can't add to its memory.")
                            .font(.footnote).foregroundStyle(Theme.textSecondary)
                    }

                    Button {
                        Task { await save() }
                    } label: {
                        if saving { ProgressView().tint(.white) } else { Text("Remember this") }
                    }
                    .buttonStyle(PrimaryButtonStyle())
                    .disabled(saving || model.isReadOnly || text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)

                    if let status {
                        Text(status).font(.footnote).foregroundStyle(failed ? .red : Theme.action)
                    }
                }
                .padding(16)
            }
            .scrollDismissesKeyboard(.interactively)
            .background(Theme.canvas.ignoresSafeArea())
            .navigationTitle("Capture")
            .navigationBarTitleDisplayMode(.inline)
        }
    }

    private func save() async {
        let note = text.trimmingCharacters(in: .whitespacesAndNewlines)
        editing = false // let the confirmation show
        saving = true
        defer { saving = false }
        do {
            struct Saved: Decodable { let success: Bool? }
            let _: Saved = try await model.api.post("intelligence/memory/remember", json: RememberRequest(
                key: "note:\(UUID().uuidString)",
                value: ["text": note, "source": "ios_capture"],
                scope: share ? "workspace" : "private"))
            text = ""
            failed = false
            status = share ? "Remembered and shared with your workspace." : "Remembered — only you can see it."
        } catch {
            model.handle(error)
            failed = true
            status = (error as? LocalizedError)?.errorDescription ?? "Couldn't save that."
        }
    }
}
