import Foundation
import Observation
import UIKit
import UserNotifications

/// App-wide state: who is signed in, which workspace is active, and the API
/// client every screen uses.
@MainActor
@Observable
final class AppModel {
    enum Phase: Equatable { case launching, signedOut, signedIn }

    private(set) var phase: Phase = .launching
    private(set) var profile: Profile?
    private(set) var workspaces: [WorkspaceSummary] = []
    /// Bumped whenever the workspace changes so screens reload their data.
    private(set) var workspaceEpoch = 0
    private var didRequestPush = false
    private var registeredPushToken: String?

    let api: APIClient

    static let serverKey = "breno.api.baseURL"
    /// Bridges UIKit's AppDelegate push callbacks (PushDelegate.swift) to
    /// this instance — there's exactly one AppModel for the app's lifetime.
    static weak var shared: AppModel?

    init(api: APIClient? = nil) {
        self.api = api ?? APIClient(baseURL: AppModel.configuredBaseURL())
        AppModel.shared = self
    }

    /// The server the user picked on the sign-in screen, else the Info.plist
    /// default.
    static func configuredBaseURL() -> URL {
        if let saved = UserDefaults.standard.string(forKey: serverKey), let url = URL(string: saved) { return url }
        let plist = Bundle.main.object(forInfoDictionaryKey: "BrenoAPIBaseURL") as? String
        return URL(string: plist ?? "http://localhost:8080")!
    }

    var activeWorkspace: WorkspaceSummary? { workspaces.first(where: \.isActive) ?? workspaces.first }
    var role: String { activeWorkspace?.role ?? profile?.role ?? "member" }
    var isReadOnly: Bool { role == "viewer" }

    func start() async {
        guard await api.hasSession else {
            phase = .signedOut
            return
        }
        do {
            try await loadIdentity()
            phase = .signedIn
            requestPushPermissionIfNeeded()
        } catch {
            // No usable session (or no network on a cold start with an
            // expired token) — ask the person to sign in rather than showing
            // stale or made-up content.
            phase = .signedOut
        }
    }

    func signIn(email: String, password: String, server: URL) async throws {
        UserDefaults.standard.set(server.absoluteString, forKey: Self.serverKey)
        await api.setBaseURL(server)
        struct Credentials: Encodable { let email: String; let password: String }
        let session: Session = try await api.post("auth/login", json: Credentials(email: email, password: password))
        await api.store(session)
        try await loadIdentity()
        phase = .signedIn
        requestPushPermissionIfNeeded()
    }

    func signOut() async {
        if let token = registeredPushToken {
            let _: [String: Bool]? = try? await api.delete("devices/\(token)")
        }
        let _: [String: String]? = try? await api.post("auth/logout")
        await api.clear()
        profile = nil
        workspaces = []
        registeredPushToken = nil
        didRequestPush = false
        phase = .signedOut
    }

    /// Asks once per launch; a decline or failure here must never block
    /// sign-in or surface an error — push is a delivery channel on top of the
    /// in-app inbox, never the source of truth.
    private func requestPushPermissionIfNeeded() {
        guard !didRequestPush else { return }
        didRequestPush = true
        Task {
            let granted = (try? await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound, .badge])) ?? false
            if granted {
                UIApplication.shared.registerForRemoteNotifications()
            }
        }
    }

    /// Called by PushDelegate once APNs hands back this device's token.
    func registerPushToken(_ token: String) async {
        guard phase == .signedIn else { return }
        let result: [String: Bool]? = try? await api.post("devices", json: DeviceRegisterRequest(token: token))
        if result?["registered"] == true {
            registeredPushToken = token
        }
    }

    func switchWorkspace(to id: String) async throws {
        struct Switch: Encodable { let orgId: String }
        let session: Session = try await api.post("auth/switch-org", json: Switch(orgId: id))
        await api.store(session)
        try await loadIdentity()
        workspaceEpoch += 1
    }

    /// Call when any request reports the session ended.
    func handle(_ error: Error) {
        if case APIError.unauthorized = error {
            profile = nil
            workspaces = []
            phase = .signedOut
        }
    }

    private func loadIdentity() async throws {
        async let me: Profile = api.get("me")
        async let list: WorkspaceList = api.get("organizations/")
        profile = try await me
        workspaces = (try? await list.organizations) ?? []
    }
}
