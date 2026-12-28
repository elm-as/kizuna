import Foundation

/// Refus explicite du serveur. `code` est stable et sert de clé de traduction.
public struct APIError: Error, Equatable, Sendable {
    public let status: Int
    public let code: String
    public let fields: [String: String]
    public init(status: Int, code: String, fields: [String: String] = [:]) { self.status = status; self.code = code; self.fields = fields }
}

/// Le serveur n'a pas pu être joint.
public struct NetworkError: Error, Sendable { public init() {} }

public protocol AuthService: Sendable {
    func register(email: String, password: String, username: String, language: String) async throws
    func login(email: String, password: String) async throws
    func forgotPassword(email: String) async throws
    func resetPassword(email: String, code: String, newPassword: String) async throws
    func logout() async
}

public protocol ProfileService: Sendable {
    func me() async throws -> Me
    func update(_ change: ProfileChange) async throws -> Me
    func verifyEmail(code: String) async throws
    func resendCode() async throws
    func deleteAccount(password: String) async throws
    func progress() async throws -> PlayerProgress
    func achievements() async throws -> [Achievement]
    func people() async throws -> [Person]
    func search(_ query: String) async throws -> [Person]
    func requestFriend(username: String) async throws
    func acceptFriend(id: String) async throws
    func removeFriend(id: String) async throws
    func block(username: String) async throws
}

public protocol QuizService: Sendable {
    /// `stale` : contenu en cache, affiché faute de réseau.
    func home() async throws -> (home: HomeContent, stale: Bool)
    func leaderboard(board: String, period: String, scope: String) async throws -> Leaderboard
    func categories() async throws -> [QuizCategory]
    func start(mode: String, category: String?) async throws -> Session
    func next(session: String) async throws -> Session
    func answer(session: String, index: Int, answer: Answer?) async throws -> AnswerResult
    func hint(session: String, index: Int, known: Int) async throws -> Session
    func abandon(session: String) async throws
    func reportQuestion(session: String, index: Int, reason: String) async throws
}

public protocol DuelService: Sendable {
    /// Se reconnecte seul ; s'arrête quand l'écoute est annulée.
    func events() -> AsyncStream<LiveEvent>
    func queue() async throws -> QueueStatus
    func search(kind: String) async throws
    func stopSearch() async throws
    func invite(friend: String?) async throws -> Duel
    func join(code: String) async throws -> Duel
    func accept(id: String) async throws -> Duel
    func decline(id: String) async throws
    func duel(id: String) async throws -> Duel
    func answer(duel: String, round: Int, choice: String) async throws -> Duel
    func forfeit(id: String) async throws -> Duel
    func rematch(id: String) async throws -> Duel
    func history() async throws -> [DuelHistoryItem]
}

public enum Load<T> { case loading, failed(Error), ready(T) }
public extension Load { var value: T? { if case .ready(let v) = self { return v }; return nil } }
