import Core
import Foundation

private struct ErrorEnvelope: Decodable {
    struct Body: Decodable { let code: String; let fields: [String: String]? }
    let error: Body
}

/// L'index doit partir même sans réponse, avec un `null` explicite : « je passe ».
private struct AnswerBody: Encodable {
    let index: Int
    let answer: Answer?
    enum Keys: String, CodingKey { case index, answer }
    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: Keys.self)
        try c.encode(index, forKey: .index)
        if let answer { try c.encode(answer, forKey: .answer) } else { try c.encodeNil(forKey: .answer) }
    }
}

private struct ReportBody: Encodable { let targetType = "question"; let sessionId: String; let index: Int; let reason: String }
private struct RoundBody: Encodable { let round: Int; let choice: String }

public actor APIClient {
    private let base: URL
    private let store: TokenStore
    private let session: URLSession
    private let deviceName: String
    private let cache: URL?
    private var refreshing: Task<Tokens, Error>?
    /// Vrai ou faux à chaque changement de session. L'application choisit son écran racine avec.
    public nonisolated let signedIn: AsyncStream<Bool>
    private let signedInOut: AsyncStream<Bool>.Continuation

    static let decoder: JSONDecoder = { let d = JSONDecoder(); d.keyDecodingStrategy = .convertFromSnakeCase; return d }()
    static let encoder: JSONEncoder = { let e = JSONEncoder(); e.keyEncodingStrategy = .convertToSnakeCase; return e }()

    public init(base: URL, store: TokenStore, session: URLSession? = nil, deviceName: String = "", cacheDirectory: URL? = nil) {
        self.base = base
        self.store = store
        self.deviceName = deviceName
        if let session { self.session = session } else {
            let c = URLSessionConfiguration.ephemeral
            c.timeoutIntervalForRequest = 15
            self.session = URLSession(configuration: c)
        }
        cache = cacheDirectory?.appending(path: "home.json")
        (signedIn, signedInOut) = AsyncStream.makeStream(of: Bool.self, bufferingPolicy: .bufferingNewest(1))
        signedInOut.yield(store.read() != nil)
    }

    private func save(_ tokens: Tokens?) {
        store.write(tokens)
        if tokens == nil, let cache { try? FileManager.default.removeItem(at: cache) }
        signedInOut.yield(tokens != nil)
    }

    private func request(_ method: String, _ path: String, _ body: Data?, _ token: String?, _ query: [String: String]) -> URLRequest {
        var url = base.appending(path: "api/v1" + path)
        if !query.isEmpty { url.append(queryItems: query.map { URLQueryItem(name: $0.key, value: $0.value) }) }
        var r = URLRequest(url: url)
        r.httpMethod = method
        if let token { r.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization") }
        if let body { r.httpBody = body; r.setValue("application/json", forHTTPHeaderField: "Content-Type") }
        return r
    }

    private func perform(_ r: URLRequest) async throws -> (Data, Int) {
        let (data, response) = try await session.data(for: r)
        return (data, (response as? HTTPURLResponse)?.statusCode ?? 0)
    }

    private func failure(_ data: Data, _ status: Int) -> Error {
        guard let e = try? Self.decoder.decode(ErrorEnvelope.self, from: data) else { return NetworkError() }
        return APIError(status: status, code: e.error.code, fields: e.error.fields ?? [:])
    }

    /// `repeatable` : l'opération est idempotente côté serveur, on peut la renvoyer après une coupure
    /// sans risquer de compter une réponse deux fois.
    private func call(_ method: String, _ path: String, body: Data? = nil, repeatable: Bool? = nil, auth: Bool = true, query: [String: String] = [:]) async throws -> Data {
        let repeatable = repeatable ?? (method == "GET")
        var attempt = 0
        while true {
            do {
                var token: String?
                if auth {
                    guard let t = store.read() else { throw APIError(status: 401, code: "unauthorized") }
                    token = t.accessToken
                }
                var (data, status) = try await perform(request(method, path, body, token, query))
                if auth, status == 401, let stale = token {
                    let fresh = try await refresh(stale: stale)
                    (data, status) = try await perform(request(method, path, body, fresh.accessToken, query))
                }
                if (200..<300).contains(status) { return data }
                guard status >= 502, repeatable, attempt < 3 else { throw failure(data, status) }
            } catch let e as URLError {
                if e.code == .cancelled { throw CancellationError() }
                guard repeatable, attempt < 3 else { throw NetworkError() }
            }
            try await Task.sleep(for: Self.backoff(attempt))
            attempt += 1
        }
    }

    /// Un seul renouvellement à la fois : les appels simultanés attendent puis réutilisent le résultat.
    private func refresh(stale: String) async throws -> Tokens {
        if let refreshing { return try await refreshing.value }
        guard let current = store.read() else { throw APIError(status: 401, code: "unauthorized") }
        if current.accessToken != stale { return current }
        // Tâche indépendante : si l'écran qui l'a déclenchée se ferme, le nouveau jeton est quand même enregistré.
        let task = Task { try await self.renew(current) }
        refreshing = task
        defer { refreshing = nil }
        return try await task.value
    }

    private func renew(_ current: Tokens) async throws -> Tokens {
        let body = try Self.encoder.encode(["refresh_token": current.refreshToken])
        let (data, status) = try await perform(request("POST", "/auth/refresh", body, nil, [:]))
        if (200..<300).contains(status) {
            let fresh = try Self.decoder.decode(Tokens.self, from: data)
            store.write(fresh)
            return fresh
        }
        let error = failure(data, status)
        // Seul un refus explicite déconnecte. Une panne du serveur ne fait pas perdre la session.
        if error is APIError, (401...403).contains(status) { save(nil) }
        throw error
    }

    private func get<T: Decodable>(_ path: String, _ query: [String: String] = [:]) async throws -> T {
        try Self.decoder.decode(T.self, from: await call("GET", path, query: query))
    }

    @discardableResult
    private func send(_ path: String, _ body: (any Encodable)? = nil, repeatable: Bool = false, auth: Bool = true) async throws -> Data {
        try await call("POST", path, body: body.map { try Self.encoder.encode($0) }, repeatable: repeatable, auth: auth)
    }

    private func post<T: Decodable>(_ path: String, _ body: (any Encodable)? = nil, repeatable: Bool = false) async throws -> T {
        let data = try await send(path, body, repeatable: repeatable)
        return try Self.decoder.decode(T.self, from: data)
    }

    /// 300 ms, 600 ms, 1,2 s… jusqu'à 10 s, avec un aléa pour ne pas reconnecter tout le monde à la même seconde.
    static func backoff(_ attempt: Int) -> Duration {
        let ms = min(10_000, 300 << min(attempt, 5))
        return .milliseconds(ms / 2 + Int.random(in: 0...(ms / 2)))
    }
}

extension APIClient: AuthService {
    public func register(email: String, password: String, username: String, language: String) async throws {
        let body = ["email": email, "password": password, "username": username, "language": language, "timezone": TimeZone.current.identifier, "platform": "ios", "device_name": deviceName]
        let data = try await send("/auth/register", body, auth: false)
        save(try Self.decoder.decode(AuthResult.self, from: data).tokens)
    }
    public func login(email: String, password: String) async throws {
        let data = try await send("/auth/login", ["email": email, "password": password, "platform": "ios", "device_name": deviceName], auth: false)
        save(try Self.decoder.decode(AuthResult.self, from: data).tokens)
    }
    public func forgotPassword(email: String) async throws { _ = try await send("/auth/password/forgot", ["email": email], auth: false) }
    public func resetPassword(email: String, code: String, newPassword: String) async throws {
        _ = try await send("/auth/password/reset", ["email": email, "code": code, "new_password": newPassword], auth: false)
    }
    /// La session locale se ferme même hors connexion.
    public func logout() async { _ = try? await send("/auth/logout"); save(nil) }
}

extension APIClient: ProfileService {
    public func me() async throws -> Me { try await get("/users/me") }
    public func update(_ change: ProfileChange) async throws -> Me {
        try Self.decoder.decode(Me.self, from: await call("PATCH", "/users/me", body: Self.encoder.encode(change), repeatable: true))
    }
    public func verifyEmail(code: String) async throws { _ = try await send("/auth/verify-email", ["code": code]) }
    public func resendCode() async throws { _ = try await send("/auth/verify-email/resend") }
    public func deleteAccount(password: String) async throws {
        _ = try await call("DELETE", "/users/me", body: Self.encoder.encode(["password": password]), repeatable: false)
        save(nil)
    }
    public func progress() async throws -> PlayerProgress { try await get("/progress") }
    public func achievements() async throws -> [Achievement] { let r: Items<Achievement> = try await get("/achievements"); return r.items }
    public func people() async throws -> [Person] { let r: Items<Person> = try await get("/friends"); return r.items }
    public func search(_ query: String) async throws -> [Person] { let r: Items<Person> = try await get("/users/search", ["q": query]); return r.items }
    public func requestFriend(username: String) async throws { _ = try await send("/friends/requests", ["username": username], repeatable: true) }
    public func acceptFriend(id: String) async throws { _ = try await send("/friends/\(id)/accept") }
    public func removeFriend(id: String) async throws { _ = try await call("DELETE", "/friends/\(id)", repeatable: true) }
    public func block(username: String) async throws { _ = try await send("/blocks", ["username": username], repeatable: true) }
}

extension APIClient: QuizService {
    public func home() async throws -> (home: HomeContent, stale: Bool) {
        do {
            let data = try await call("GET", "/home")
            let home = try Self.decoder.decode(HomeContent.self, from: data)
            if let cache { try? data.write(to: cache, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication]) }
            return (home, false)
        } catch is NetworkError {
            guard let cache, let data = try? Data(contentsOf: cache), let home = try? Self.decoder.decode(HomeContent.self, from: data) else { throw NetworkError() }
            return (home, true)
        }
    }
    public func leaderboard(board: String, period: String, scope: String) async throws -> Leaderboard { try await get("/leaderboards", ["board": board, "period": period, "scope": scope]) }
    public func categories() async throws -> [QuizCategory] { let r: Items<QuizCategory> = try await get("/quizzes/categories"); return r.items }
    public func start(mode: String, category: String?) async throws -> Session {
        var body = ["mode": mode]
        body["category"] = category
        return try await post("/sessions", body)
    }
    public func next(session: String) async throws -> Session { try await post("/sessions/\(session)/next", repeatable: true) }
    public func answer(session: String, index: Int, answer: Answer?) async throws -> AnswerResult {
        try await post("/sessions/\(session)/answers", AnswerBody(index: index, answer: answer), repeatable: true)
    }
    public func hint(session: String, index: Int, known: Int) async throws -> Session { try await post("/sessions/\(session)/hints", ["index": index, "known": known], repeatable: true) }
    public func abandon(session: String) async throws { _ = try await send("/sessions/\(session)/abandon", repeatable: true) }
    public func reportQuestion(session: String, index: Int, reason: String) async throws {
        _ = try await send("/reports", ReportBody(sessionId: session, index: index, reason: reason), repeatable: true)
    }
}

extension APIClient: DuelService {
    public func queue() async throws -> QueueStatus { try await get("/matchmaking") }
    public func search(kind: String) async throws { _ = try await send("/matchmaking", ["kind": kind], repeatable: true) }
    public func stopSearch() async throws { _ = try await call("DELETE", "/matchmaking", repeatable: true) }
    public func invite(friend: String?) async throws -> Duel {
        var body: [String: String] = [:]
        body["opponent"] = friend
        return try await post("/duels", body)
    }
    public func join(code: String) async throws -> Duel { try await post("/duels/join", ["code": code]) }
    public func accept(id: String) async throws -> Duel { try await post("/duels/\(id)/accept") }
    public func decline(id: String) async throws { _ = try await send("/duels/\(id)/decline") }
    public func duel(id: String) async throws -> Duel { try await get("/duels/\(id)") }
    public func answer(duel: String, round: Int, choice: String) async throws -> Duel { try await post("/duels/\(duel)/answers", RoundBody(round: round, choice: choice), repeatable: true) }
    public func forfeit(id: String) async throws -> Duel { try await post("/duels/\(id)/forfeit", repeatable: true) }
    public func rematch(id: String) async throws -> Duel { try await post("/duels/\(id)/rematch") }
    public func history() async throws -> [DuelHistoryItem] { let r: Items<DuelHistoryItem> = try await get("/duels"); return r.items }

    /// Flux temps réel avec reconnexion. À chaque ouverture, le serveur renvoie l'état du duel en cours.
    public nonisolated func events() -> AsyncStream<LiveEvent> {
        AsyncStream { out in
            let task = Task {
                var failures = 0
                while !Task.isCancelled {
                    guard let socket = await self.socket() else { break }
                    socket.resume()
                    await withTaskCancellationHandler {
                        do {
                            var open = false
                            while true {
                                let message = try await socket.receive()
                                // Le serveur envoie toujours « hello » en premier : la liaison est prouvée par ce premier message.
                                if !open { open = true; failures = 0; out.yield(.connected) }
                                if case .string(let text) = message, let event = Self.parse(text) { out.yield(event) }
                            }
                        } catch {}
                    } onCancel: { socket.cancel(with: .goingAway, reason: nil) }
                    if Task.isCancelled { break }
                    out.yield(.disconnected)
                    // Une poignée de main refusée ne donne pas son motif : un appel simple renouvelle le jeton s'il a expiré.
                    _ = try? await self.queue()
                    try? await Task.sleep(for: Self.backoff(failures))
                    failures += 1
                }
                out.finish()
            }
            out.onTermination = { _ in task.cancel() }
        }
    }

    private func socket() -> URLSessionWebSocketTask? {
        guard let token = store.read()?.accessToken, var parts = URLComponents(url: base.appending(path: "api/v1/realtime"), resolvingAgainstBaseURL: false) else { return nil }
        parts.scheme = parts.scheme == "https" ? "wss" : "ws"
        guard let url = parts.url else { return nil }
        var r = URLRequest(url: url)
        r.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        return session.webSocketTask(with: r)
    }

    static func parse(_ text: String) -> LiveEvent? {
        struct Kind: Decodable { let type: String }
        struct Message<T: Decodable>: Decodable { let data: T }
        struct Invitation: Decodable { let duelId: String }
        let raw = Data(text.utf8)
        switch (try? decoder.decode(Kind.self, from: raw))?.type {
        case "duel.state": return (try? decoder.decode(Message<Duel>.self, from: raw)).map { .duel($0.data) }
        case "duel.invitation": return (try? decoder.decode(Message<Invitation>.self, from: raw)).map { .invitation($0.data.duelId) }
        case "matchmaking.ended": return .searchEnded
        default: return nil // type ajouté plus tard côté serveur
        }
    }
}
