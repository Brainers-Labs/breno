import AVFoundation
import Observation

/// Push-to-talk recorder: records AAC to a temporary file while the person
/// holds the button. The file is sent to /voice/transcribe and then deleted.
@MainActor
@Observable
final class VoiceRecorder {
    enum State: Equatable { case idle, recording, denied }

    private(set) var state: State = .idle
    private var recorder: AVAudioRecorder?

    func start() async {
        guard await AVAudioApplication.requestRecordPermission() else {
            state = .denied
            return
        }
        let session = AVAudioSession.sharedInstance()
        do {
            try session.setCategory(.playAndRecord, mode: .spokenAudio, options: [.defaultToSpeaker, .allowBluetoothHFP])
            try session.setActive(true)
            let url = FileManager.default.temporaryDirectory.appendingPathComponent("voice-\(UUID().uuidString).m4a")
            let settings: [String: Any] = [
                AVFormatIDKey: kAudioFormatMPEG4AAC,
                AVSampleRateKey: 16_000,
                AVNumberOfChannelsKey: 1,
                AVEncoderAudioQualityKey: AVAudioQuality.high.rawValue,
            ]
            let r = try AVAudioRecorder(url: url, settings: settings)
            r.record()
            recorder = r
            state = .recording
        } catch {
            state = .idle
        }
    }

    /// Stops recording and returns the file, or nil if nothing was captured.
    func stop() -> URL? {
        guard let r = recorder else { return nil }
        let duration = r.currentTime
        r.stop()
        recorder = nil
        state = .idle
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        // Ignore accidental taps.
        return duration >= 0.5 ? r.url : nil
    }
}
