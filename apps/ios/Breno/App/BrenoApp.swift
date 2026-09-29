import SwiftUI

@main
struct BrenoApp: App {
    @UIApplicationDelegateAdaptor(PushDelegate.self) private var pushDelegate
    @State private var model = AppModel()

    var body: some Scene {
        WindowGroup {
            RootView()
                .environment(model)
                .tint(Theme.action)
                .task { await model.start() }
        }
    }
}

struct RootView: View {
    @Environment(AppModel.self) private var model
    @State private var tab: Tab = .home

    enum Tab: Hashable { case home, ask, capture, approvals, you }

    var body: some View {
        switch model.phase {
        case .launching:
            ZStack { Theme.canvas.ignoresSafeArea(); ProgressView() }
        case .signedOut:
            SignInView()
        case .signedIn:
            TabView(selection: $tab) {
                HomeView(openApprovals: { tab = .approvals })
                    .tabItem { Label("Home", systemImage: "sun.horizon") }.tag(Tab.home)
                AskView()
                    .tabItem { Label("Ask", systemImage: "sparkles") }.tag(Tab.ask)
                CaptureView()
                    .tabItem { Label("Capture", systemImage: "plus.circle") }.tag(Tab.capture)
                ApprovalsView()
                    .tabItem { Label("Approvals", systemImage: "checkmark.seal") }.tag(Tab.approvals)
                YouView()
                    .tabItem { Label("You", systemImage: "person.crop.circle") }.tag(Tab.you)
            }
            // Reload every screen when the workspace changes.
            .id(model.workspaceEpoch)
        }
    }
}
