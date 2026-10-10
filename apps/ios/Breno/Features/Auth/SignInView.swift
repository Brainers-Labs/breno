import SwiftUI

struct SignInView: View {
    @Environment(AppModel.self) private var model
    @State private var email = ""
    @State private var password = ""
    @State private var server = AppModel.configuredBaseURL().absoluteString
    @State private var showServer = false
    @State private var busy = false
    @State private var error: String?

    var body: some View {
        ZStack {
            Theme.canvas.ignoresSafeArea()
            ScrollView {
                VStack(alignment: .leading, spacing: 24) {
                    VStack(alignment: .leading, spacing: 6) {
                        Text("Breno").font(.largeTitle.weight(.bold)).foregroundStyle(Theme.textPrimary)
                        Text("Intelligence that stays with you.").foregroundStyle(Theme.textSecondary)
                    }
                    .padding(.top, 48)

                    VStack(spacing: 12) {
                        TextField("Email", text: $email)
                            .textContentType(.username)
                            .keyboardType(.emailAddress)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .fieldStyle()
                        SecureField("Password", text: $password)
                            .textContentType(.password)
                            .fieldStyle()
                    }

                    if let error {
                        Text(error).font(.footnote).foregroundStyle(.red)
                    }

                    Button {
                        Task { await submit() }
                    } label: {
                        if busy { ProgressView().tint(.white) } else { Text("Sign in") }
                    }
                    .buttonStyle(PrimaryButtonStyle())
                    .disabled(busy || email.isEmpty || password.isEmpty)

                    DisclosureGroup("Server", isExpanded: $showServer) {
                        TextField("https://api.example.com", text: $server)
                            .keyboardType(.URL)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .fieldStyle()
                            .padding(.top, 8)
                    }
                    .font(.footnote)
                    .foregroundStyle(Theme.textSecondary)

                    Text("New to Breno? Create your account on the web — your workspace starts free on the Solo plan.")
                        .font(.footnote)
                        .foregroundStyle(Theme.textSecondary)
                }
                .padding(24)
            }
        }
    }

    private func submit() async {
        guard let url = URL(string: server.trimmingCharacters(in: .whitespaces)), url.scheme != nil else {
            error = "Enter a valid server address."
            return
        }
        busy = true
        error = nil
        defer { busy = false }
        do {
            try await model.signIn(email: email.trimmingCharacters(in: .whitespaces).lowercased(), password: password, server: url)
        } catch {
            self.error = (error as? LocalizedError)?.errorDescription ?? "Sign-in failed."
        }
    }
}

extension View {
    func fieldStyle() -> some View {
        padding(.horizontal, 14)
            .frame(minHeight: 48)
            .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).stroke(Theme.border))
    }
}
