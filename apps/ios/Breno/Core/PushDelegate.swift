import UIKit

/// Bridges UIKit's push-registration callbacks into AppModel — SwiftUI's
/// App protocol has no equivalent hook for
/// didRegisterForRemoteNotificationsWithDeviceToken, so this is wired in via
/// @UIApplicationDelegateAdaptor in BrenoApp.swift.
final class PushDelegate: NSObject, UIApplicationDelegate {
    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        let token = deviceToken.map { String(format: "%02x", $0) }.joined()
        Task { @MainActor in
            await AppModel.shared?.registerPushToken(token)
        }
    }

    func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: Error) {
        // Expected on the Simulator and on any build without the Push
        // Notifications capability signed — never worth surfacing to the
        // person, push is a delivery channel on top of the in-app inbox.
    }
}
