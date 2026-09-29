import PhotosUI
import SwiftUI

/// Tap to add a photo: the camera, or one from the library. Sends it to
/// /photo/describe and hands back the extracted text, the same shape as
/// MicButton for voice.
struct PhotoButton: View {
    @Environment(AppModel.self) private var model
    @State private var showSourceMenu = false
    @State private var showCamera = false
    @State private var showPicker = false
    @State private var pickerItem: PhotosPickerItem?
    @State private var describing = false
    let onText: (String) -> Void
    let onError: (String) -> Void

    /// false on the Simulator, and on any device with no camera.
    private var cameraAvailable: Bool { UIImagePickerController.isSourceTypeAvailable(.camera) }

    var body: some View {
        Button {
            showSourceMenu = true
        } label: {
            ZStack {
                Circle()
                    .fill(Theme.surfaceSubtle)
                    .frame(width: 44, height: 44)
                if describing {
                    ProgressView()
                } else {
                    Image(systemName: "camera.fill").foregroundStyle(Theme.textPrimary)
                }
            }
        }
        .disabled(describing)
        .accessibilityLabel("Add a photo")
        .confirmationDialog("Add a photo", isPresented: $showSourceMenu, titleVisibility: .hidden) {
            if cameraAvailable {
                Button("Take Photo") { showCamera = true }
            }
            Button("Choose Photo") {
                // Reset first: PhotosPicker's onChange only fires on a
                // changed value, so picking the same photo twice in a row
                // would otherwise silently do nothing the second time.
                pickerItem = nil
                showPicker = true
            }
            Button("Cancel", role: .cancel) {}
        }
        .photosPicker(isPresented: $showPicker, selection: $pickerItem, matching: .images)
        .onChange(of: pickerItem) { _, item in
            guard let item else { return }
            Task {
                guard let data = try? await item.loadTransferable(type: Data.self) else {
                    onError("Couldn't load that photo.")
                    return
                }
                await describe(data, mimeType: "image/jpeg")
            }
        }
        .fullScreenCover(isPresented: $showCamera) {
            CameraCapture { data in
                if let data { Task { await describe(data, mimeType: "image/jpeg") } }
            }
            .ignoresSafeArea()
        }
    }

    private func describe(_ data: Data, mimeType: String) async {
        describing = true
        defer { describing = false }
        let tmp = FileManager.default.temporaryDirectory.appendingPathComponent("photo-\(UUID().uuidString).jpg")
        do {
            try data.write(to: tmp)
            defer { try? FileManager.default.removeItem(at: tmp) }
            let d: PhotoDescription = try await model.api.upload("photo/describe", fileURL: tmp, mimeType: mimeType)
            let text = d.text.trimmingCharacters(in: .whitespacesAndNewlines)
            if text.isEmpty { onError("Couldn't find anything to read in that photo.") } else { onText(text) }
        } catch {
            model.handle(error)
            onError((error as? LocalizedError)?.errorDescription ?? "Photo capture isn't available right now.")
        }
    }
}

/// UIKit camera capture, wrapped for SwiftUI (no PhotosPicker equivalent for
/// the camera yet). Hands back JPEG data, or nil if cancelled.
private struct CameraCapture: UIViewControllerRepresentable {
    let onCapture: (Data?) -> Void

    func makeUIViewController(context: Context) -> UIImagePickerController {
        let picker = UIImagePickerController()
        picker.sourceType = .camera
        picker.delegate = context.coordinator
        return picker
    }

    func updateUIViewController(_ uiViewController: UIImagePickerController, context: Context) {}

    func makeCoordinator() -> Coordinator { Coordinator(onCapture: onCapture) }

    final class Coordinator: NSObject, UIImagePickerControllerDelegate, UINavigationControllerDelegate {
        let onCapture: (Data?) -> Void
        init(onCapture: @escaping (Data?) -> Void) { self.onCapture = onCapture }

        func imagePickerController(_ picker: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
            picker.dismiss(animated: true)
            let image = info[.editedImage] as? UIImage ?? info[.originalImage] as? UIImage
            onCapture(image?.jpegData(compressionQuality: 0.85))
        }

        func imagePickerControllerDidCancel(_ picker: UIImagePickerController) {
            picker.dismiss(animated: true)
            onCapture(nil)
        }
    }
}
