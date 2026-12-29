import Core
import DesignSystem
import SwiftUI

@MainActor @Observable
public final class AuthModel {
    enum Step { case register, login, forgot, reset }
    private(set) var step = Step.register
    private(set) var busy = false
    private(set) var error: Error?
    private(set) var notice: String?
    // Une variable par ligne : @Observable refuse les déclarations groupées.
    var email = ""
    var password = ""
    var username = ""
    var code = ""
    private let service: AuthService

    public init(service: AuthService) { self.service = service }

    func go(_ s: Step, notice: String? = nil) { step = s; error = nil; self.notice = notice }

    var ready: Bool {
        guard !email.isEmpty else { return false }
        switch step {
        case .login: return !password.isEmpty
        case .register: return password.count >= 10 && username.count >= 3
        case .forgot: return true
        case .reset: return password.count >= 10 && !code.isEmpty
        }
    }

    func submit() async {
        guard ready, !busy else { return }
        busy = true; error = nil; notice = nil
        defer { busy = false }
        do {
            switch step {
            case .login: try await service.login(email: email, password: password)
            case .register:
                let language = Locale.preferredLanguages.first?.hasPrefix("fr") == true ? "fr" : "en"
                try await service.register(email: email, password: password, username: username, language: language)
            case .forgot:
                try await service.forgotPassword(email: email)
                go(.reset, notice: L("code_sent"))
            case .reset:
                try await service.resetPassword(email: email, code: code, newPassword: password)
                go(.login, notice: L("password_changed"))
            }
        } catch { self.error = error }
    }
}

public struct AuthView: View {
    @State private var model: AuthModel
    public init(service: AuthService) { _model = State(initialValue: AuthModel(service: service)) }

    public var body: some View {
        Page(maxWidth: 460) {
            ArtPanel("couverture", minHeight: 420, slant: Slant(bottomRight: 30), crop: UnitPoint(x: 0.5, y: 0.45), framed: false) {
                VStack(alignment: .leading, spacing: 0) {
                    Shout("Kizuna").slam(from: 1.6).accessibilityAddTraits(.isHeader)
                    Caption(L("tagline"), font: .body).padding(.leading, 6)
                }
                .padding(EdgeInsets(top: 260, leading: 14, bottom: 24, trailing: 40)).pinned(.bottomLeading)
            }
            .bleed().padding(.top, -20)
            if let n = model.notice { Notice(n) }
            if let e = model.error { Notice(errorText(e)) }
            field(L("email"), text: $model.email, type: .emailAddress).keyboardType(.emailAddress)
            if model.step == .reset { field(L("code"), text: $model.code, type: .oneTimeCode) }
            if model.step == .register { field(L("username"), text: $model.username, type: .username, help: L("username_help")) }
            if model.step != .forgot {
                VStack(alignment: .leading, spacing: 4) {
                    SecureField(L(model.step == .reset ? "new_password" : "password"), text: $model.password)
                        .textContentType(passwordType).modifier(FieldStyle()).submitLabel(.go).onSubmit { submit() }
                    if model.step != .login { Text(L("password_help")).font(.footnote).foregroundStyle(Palette.muted) }
                }
            }
            Button(action: submit) { if model.busy { ProgressView() } else { Text(L(action)) } }
                .buttonStyle(.primary).disabled(!model.ready || model.busy)
            VStack(alignment: .leading, spacing: 12) {
                if model.step != .login { Button(L("have_account")) { model.go(.login) } }
                if model.step == .login {
                    Button(L("no_account")) { model.go(.register) }
                    Button(L("forgot")) { model.go(.forgot) }
                }
            }
        }
        // Le dessin monte jusqu'en haut de l'écran, sous l'heure.
        .ignoresSafeArea(.container, edges: .top)
    }

    private var action: String {
        switch model.step { case .login: "sign_in"; case .register: "create_account"; case .forgot: "send_code"; case .reset: "set_password" }
    }
    private var passwordType: UITextContentType {
        #if DEBUG
        // Les tests d'interface ne peuvent pas saisir de texte quand iOS propose un mot de passe fort.
        if UserDefaults.standard.bool(forKey: "noPasswordSuggestion") { return .oneTimeCode }
        #endif
        return model.step == .login ? .password : .newPassword
    }
    private func submit() { Task { await model.submit() } }

    private func field(_ label: String, text: Binding<String>, type: UITextContentType, help: String? = nil) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            TextField(label, text: text).textContentType(type).textInputAutocapitalization(.never).autocorrectionDisabled().modifier(FieldStyle())
            if let help { Text(help).font(.footnote).foregroundStyle(Palette.muted) }
        }
    }
}
