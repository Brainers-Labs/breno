import SwiftUI

/// Hold to talk: records while pressed, then sends the audio to
/// /voice/transcribe and hands back the text.
struct MicButton: View {
    @Environment(AppModel.self) private var model
    @State private var recorder = VoiceRecorder()
    @State private var transcribing = false
    let onText: (String) -> Void
    let onError: (String) -> Void

    var body: some View {
        let recording = recorder.state == .recording
        ZStack {
            Circle()
                .fill(recording ? Theme.intelligence : Theme.surfaceSubtle)
                .frame(width: 44, height: 44)
                .scaleEffect(recording ? 1.12 : 1)
                .animation(.easeInOut(duration: 0.2), value: recording)
            if transcribing {
                ProgressView()
            } else {
                Image(systemName: "mic.fill").foregroundStyle(recording ? Theme.forest : Theme.textPrimary)
            }
        }
        .accessibilityLabel(recording ? "Recording — release to stop" : "Hold to talk")
        .accessibilityAddTraits(.isButton)
        .gesture(
            DragGesture(minimumDistance: 0)
                .onChanged { _ in
                    if recorder.state == .idle && !transcribing { Task { await recorder.start() } }
                }
                .onEnded { _ in
                    guard let file = recorder.stop() else {
                        if recorder.state == .denied { onError("Allow microphone access in Settings to use voice.") }
                        return
                    }
                    Task { await transcribe(file) }
                }
        )
    }

    private func transcribe(_ file: URL) async {
        transcribing = true
        defer {
            transcribing = false
            try? FileManager.default.removeItem(at: file)
        }
        do {
            let t: Transcript = try await model.api.upload("voice/transcribe", fileURL: file, mimeType: "audio/m4a")
            let text = t.text.trimmingCharacters(in: .whitespacesAndNewlines)
            if text.isEmpty { onError("Didn't catch that — try again.") } else { onText(text) }
        } catch {
            model.handle(error)
            onError((error as? LocalizedError)?.errorDescription ?? "Voice isn't available right now.")
        }
    }
}
