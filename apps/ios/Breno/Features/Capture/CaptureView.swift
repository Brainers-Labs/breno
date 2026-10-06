import SwiftUI

/// Hear something → capture it → it lands in your knowledge. Type a note,
/// hold to speak, read a photo, or paste a link; every capture becomes an
/// item in the Knowledge library (see KnowledgeCapture).
struct CaptureView: View {
    @Environment(AppModel.self) private var model
    @State private var text = ""
    @State private var saving = false
    @State private var status: String?
    @State private var failed = false
    @FocusState private var editing: Bool

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    Text("Add something to your knowledge — a note, a decision, a fact, or a link.")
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

                    if model.isReadOnly {
                        Text("You have view-only access to this workspace, so you can't add to its knowledge.")
                            .font(.footnote).foregroundStyle(Theme.textSecondary)
                    } else {
                        Text(destinationNote)
                            .font(.footnote).foregroundStyle(Theme.textSecondary)
                    }

                    Button {
                        Task { await save() }
                    } label: {
                        if saving { ProgressView().tint(.white) } else { Text("Save to knowledge") }
                    }
                    .buttonStyle(PrimaryButtonStyle())
                    .disabled(saving || model.isReadOnly || text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)

                    if let status {
                        Text(status).font(.footnote).foregroundStyle(failed ? .red : Theme.action)
                            .accessibilityIdentifier("capture.status")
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

    /// Captures land in the workspace's library, which everyone in the
    /// workspace can read — say so rather than implying they're private.
    private var destinationNote: String {
        let name = model.activeWorkspace?.name ?? "this workspace"
        if (model.activeWorkspace?.memberCount ?? 1) > 1 {
            return "Saved to \(name)'s knowledge, where everyone in the workspace can find it."
        }
        return "Saved to \(name)'s knowledge."
    }

    private func save() async {
        let note = text.trimmingCharacters(in: .whitespacesAndNewlines)
        editing = false // let the confirmation show
        saving = true
        defer { saving = false }
        do {
            let outcome = try await KnowledgeCapture.save(note, using: model.api)
            text = ""
            failed = false
            status = outcome.message
        } catch {
            model.handle(error)
            failed = true
            status = (error as? LocalizedError)?.errorDescription ?? "Couldn't save that."
        }
    }
}
