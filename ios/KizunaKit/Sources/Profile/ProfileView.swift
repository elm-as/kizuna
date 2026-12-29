import Core
import DesignSystem
import SwiftUI

@MainActor @Observable
final class ProfileModel {
    struct Content { var me: Me; var progress: PlayerProgress; var achievements: [Achievement]; var people: [Person] }
    private(set) var content: Load<Content> = .loading
    private(set) var results: [Person]?
    private(set) var busy = false
    private(set) var error: Error?
    private let service: ProfileService, auth: AuthService
    init(service: ProfileService, auth: AuthService) { self.service = service; self.auth = auth }

    func refresh() async { do { try await load() } catch is CancellationError {} catch { if content.value == nil { content = .failed(error) } else { self.error = error } } }

    private func load() async throws {
        async let me = service.me(), progress = service.progress(), achievements = service.achievements(), people = service.people()
        content = .ready(Content(me: try await me, progress: try await progress, achievements: try await achievements, people: try await people))
    }

    private func act(_ work: () async throws -> Void) async {
        guard !busy else { return }
        busy = true; error = nil
        defer { busy = false }
        do { try await work() } catch { self.error = error }
    }

    func update(_ c: ProfileChange) async { await act { let me = try await service.update(c); if var v = content.value { v.me = me; content = .ready(v) } } }
    func verify(_ code: String) async { await act { try await service.verifyEmail(code: code); try await load() } }
    func resend() async { await act { try await service.resendCode() } }
    func logout() async { await auth.logout() }
    func delete(password: String) async { await act { try await service.deleteAccount(password: password) } }

    func search(_ text: String) async {
        let q = text.trimmingCharacters(in: .whitespaces)
        guard q.count >= 2 else { results = nil; return }
        try? await Task.sleep(for: .milliseconds(300)) // attend la fin de la frappe
        guard !Task.isCancelled else { return }
        do { results = try await service.search(q); error = nil } catch { if !Task.isCancelled { self.error = error } }
    }

    enum Action { case request, accept, remove, block }
    func social(_ a: Action, _ p: Person, query: String) async {
        await act {
            switch a {
            case .request: try await service.requestFriend(username: p.username)
            case .accept: try await service.acceptFriend(id: p.id)
            case .remove: try await service.removeFriend(id: p.id)
            case .block: try await service.block(username: p.username)
            }
            try await load()
        }
        await search(query)
    }
}

public struct ProfileView: View {
    @State private var model: ProfileModel
    @State private var query = ""
    @State private var code = ""
    @State private var password = ""
    @State private var deleting = false
    @State private var blocking: Person?
    @Binding private var theme: String
    private let onChallenge: (String) -> Void

    public init(service: ProfileService, auth: AuthService, theme: Binding<String>, onChallenge: @escaping (String) -> Void) {
        _model = State(initialValue: ProfileModel(service: service, auth: auth)); _theme = theme; self.onChallenge = onChallenge
    }

    public var body: some View {
        Group {
            switch model.content {
            case .loading: LoadingView()
            case .failed(let e): ErrorView(e) { run { await model.refresh() } }
            case .ready(let c): page(c).refreshable { await model.refresh() }
            }
        }
        .task { await model.refresh() }
        .task(id: query) { await model.search(query) }
        .alert(L("block_title", blocking?.username ?? ""), isPresented: Binding(get: { blocking != nil }, set: { if !$0 { blocking = nil } }), presenting: blocking) { p in
            Button(L("block"), role: .destructive) { act(.block, p) }
            Button(L("cancel"), role: .cancel) {}
        } message: { _ in Text(L("block_body")) }
        .alert(L("delete_account"), isPresented: $deleting) {
            SecureField(L("password"), text: $password)
            Button(L("delete_confirm"), role: .destructive) { let p = password; password = ""; run { await model.delete(password: p) } }
            Button(L("cancel"), role: .cancel) { password = "" }
        } message: { Text(L("delete_body")) }
    }

    private func run(_ work: @escaping () async -> Void) { Task { await work() } }

    private func page(_ c: ProfileModel.Content) -> some View {
        Page {
            HStack(spacing: 16) {
                Avatar(c.me.avatar, size: 112, lit: true)
                VStack(alignment: .leading) { Text(c.me.username).font(.display(28)).lineLimit(1).minimumScaleFactor(0.5).accessibilityAddTraits(.isHeader); if !c.me.bio.isEmpty { Text(c.me.bio) } }
            }
            if let e = model.error { Notice(errorText(e)) }
            HStack(alignment: .top) { Stat(L("level"), "\(c.progress.level)"); Stat("XP", "\(c.progress.xp)"); Stat(L("days_streak"), "\(c.progress.streak.current)") }
            if !c.me.emailVerified { verify(c.me) }
            friends(c.people)
            SectionTitle(L("achievements"))
            ForEach(c.achievements) { achievement($0) }
            settings(c.me)
        }
    }

    private func verify(_ me: Me) -> some View {
        Panel(tone: true) {
            Text(L("verify_title")).font(.title3.bold())
            Text(L("verify_body", me.email))
            TextField(L("code"), text: $code).textContentType(.oneTimeCode).textInputAutocapitalization(.characters).autocorrectionDisabled().modifier(FieldStyle())
            Button(L("verify")) { run { await model.verify(code) } }.buttonStyle(.primary).disabled(code.count < 8)
            Button(L("resend")) { run { await model.resend() } }.buttonStyle(.secondary)
        }
    }

    @ViewBuilder private func friends(_ people: [Person]) -> some View {
        SectionTitle(L("friends"))
        TextField(L("find_player"), text: $query).textInputAutocapitalization(.never).autocorrectionDisabled().modifier(FieldStyle())
        let shown = model.results ?? people
        if shown.isEmpty { Text(L(model.results == nil ? "no_friends" : "no_player")).foregroundStyle(Palette.muted) }
        ForEach(shown) { p in
            HStack(spacing: 12) {
                Avatar(p.avatar, size: 44)
                VStack(alignment: .leading) {
                    Text(p.username).font(.headline)
                    Text(p.relation == "request_sent" ? L("request_sent") : p.relation == "request_received" ? L("request_received") : L("level_n", p.level)).font(.footnote).foregroundStyle(Palette.muted)
                }
                Spacer()
                switch p.relation {
                case "friend": Button(L("challenge")) { onChallenge(p.username) }
                case "request_received": Button(L("accept")) { act(.accept, p) }
                case "request_sent": Button(L("cancel")) { act(.remove, p) }
                default: Button(L("add")) { act(.request, p) }
                }
                Menu {
                    if p.relation == "friend" { Button(L("remove")) { act(.remove, p) } }
                    if p.relation == "request_received" { Button(L("decline")) { act(.remove, p) } }
                    Button(L("block"), role: .destructive) { blocking = p }
                } label: { Image(systemName: "ellipsis").frame(width: 44, height: 44) }
                .accessibilityLabel(p.username)
            }
        }
    }
    private func act(_ a: ProfileModel.Action, _ p: Person) { run { await model.social(a, p, query: query) } }

    private func achievement(_ a: Achievement) -> some View {
        Panel(a.unlockedAt == nil ? .plain : .win, padding: 14) {
            HStack { Text(a.name).font(.headline); Spacer(); Text("\(a.xp) XP").font(.subheadline.bold()) }
            Text(a.description).font(.subheadline)
            if a.unlockedAt == nil { Meter(Double(a.progress) / Double(max(a.threshold, 1))); Text("\(a.progress) / \(a.threshold)").font(.footnote) }
        }
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder private func settings(_ me: Me) -> some View {
        SectionTitle(L("settings"))
        Text(L("avatar")).font(.headline)
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 72), spacing: 10)], alignment: .leading, spacing: 10) {
            ForEach(avatars, id: \.self) { key in
                Button { run { await model.update(ProfileChange(avatar: key)) } } label: { Avatar(key, size: 72, lit: key == me.avatar).opacity(key == me.avatar ? 1 : 0.75) }
                    .buttonStyle(.plain).accessibilityLabel(L("avatar_n", key)).accessibilityAddTraits(key == me.avatar ? .isSelected : [])
            }
        }
        choice("theme", theme, [("system", L("theme_system")), ("light", L("theme_light")), ("dark", L("theme_dark"))]) { theme = $0 }
        // Le nom d'une langue s'écrit dans cette langue.
        choice("language", me.language, [("fr", "Français"), ("en", "English")]) { v in run { await model.update(ProfileChange(language: v)) } }
        choice("visibility", me.visibility, [("public", L("vis_public")), ("friends", L("vis_friends")), ("private", L("vis_private"))]) { v in run { await model.update(ProfileChange(visibility: v)) } }
        Button(L("logout")) { run { await model.logout() } }.buttonStyle(.secondary)
        Button(L("delete_account"), role: .destructive) { deleting = true }.foregroundStyle(Palette.wrong).frame(minHeight: 44)
    }

    private func choice(_ title: String, _ value: String, _ options: [(String, String)], _ set: @escaping (String) -> Void) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(L(title)).font(.headline)
            Picker(L(title), selection: Binding(get: { value }, set: set)) { ForEach(options, id: \.0) { Text($0.1).tag($0.0) } }.pickerStyle(.segmented)
        }
    }
}
