import Foundation

// Modèles du contrat OpenAPI. Les noms JSON en snake_case sont convertis par le décodeur.
// Les valeurs calculées (points, XP, cotes) viennent toujours du serveur.

public struct Tokens: Codable, Equatable, Sendable {
    public var accessToken: String
    public var refreshToken: String
    public init(accessToken: String, refreshToken: String) { self.accessToken = accessToken; self.refreshToken = refreshToken }
}

public struct AuthResult: Decodable, Sendable { public let tokens: Tokens }

public struct Me: Decodable, Sendable {
    public let id, username, email: String
    public let emailVerified: Bool
    public let bio, avatar, language, timezone, visibility: String
    public let country: String?
}

public struct ProfileChange: Encodable, Sendable {
    public var avatar, language, visibility: String?
    public init(avatar: String? = nil, language: String? = nil, visibility: String? = nil) { self.avatar = avatar; self.language = language; self.visibility = visibility }
}

public struct Streak: Decodable, Sendable { public let current, longest: Int; public let playedToday: Bool }

public struct PlayerProgress: Decodable, Sendable {
    public let level, xp, xpIntoLevel, xpForNext: Int
    public let streak: Streak
}

public struct Items<T: Decodable & Sendable>: Decodable, Sendable { public let items: [T] }

public struct QuizMode: Decodable, Identifiable, Hashable, Sendable {
    public let code, name, description, challenge: String
    public let questions, lives, totalMs: Int
    public let played: Bool
    public var id: String { code }
}

public struct QuizCategory: Decodable, Identifiable, Hashable, Sendable {
    public let id, name: String
    public let questions: Int
    public init(id: String, name: String, questions: Int) { self.id = id; self.name = name; self.questions = questions }
}

public struct DuelSummaryCard: Decodable, Sendable { public let rating, games, wins: Int; public let division: String }

/// Bloc d'accueil choisi par le serveur. Un type inconnu ou illisible est ignoré : l'accueil évolue sans nouvelle version.
public enum HomeSection: Decodable, Sendable {
    case daily(QuizMode), quick(QuizMode), resume(Session), duel(DuelSummaryCard), ranking(Leaderboard), modes([QuizMode]), unknown

    private enum Keys: String, CodingKey { case type, data }
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Keys.self)
        switch try c.decode(String.self, forKey: .type) {
        case "daily": self = (try? .daily(c.decode(QuizMode.self, forKey: .data))) ?? .unknown
        case "quick": self = (try? .quick(c.decode(QuizMode.self, forKey: .data))) ?? .unknown
        case "resume": self = (try? .resume(c.decode(Session.self, forKey: .data))) ?? .unknown
        case "duel": self = (try? .duel(c.decode(DuelSummaryCard.self, forKey: .data))) ?? .unknown
        case "ranking": self = (try? .ranking(c.decode(Leaderboard.self, forKey: .data))) ?? .unknown
        case "modes": self = (try? .modes(c.decode(Items<QuizMode>.self, forKey: .data).items)) ?? .unknown
        default: self = .unknown
        }
    }
}

public struct HomeContent: Decodable, Sendable { public let progress: PlayerProgress; public let sections: [HomeSection] }

public struct Option: Codable, Identifiable, Hashable, Sendable {
    public let id, label: String
    public init(id: String, label: String) { self.id = id; self.label = label }
}

public struct Answer: Codable, Equatable, Sendable {
    public var choice: String?
    public var order: [String]?
    public var pairs: [String: String]?
    public var text: String?
    public init(choice: String? = nil, order: [String]? = nil, pairs: [String: String]? = nil, text: String? = nil) {
        self.choice = choice; self.order = order; self.pairs = pairs; self.text = text
    }

    public func isComplete(for q: Question) -> Bool {
        switch q.interaction {
        case "ordering": return order?.count == q.options.count
        case "matching": return pairs?.count == q.left.count
        case "text": return !(text ?? "").trimmingCharacters(in: .whitespaces).isEmpty
        default: return choice != nil
        }
    }

    /// Retire l'élément s'il est déjà placé, sinon l'ajoute à la suite.
    public mutating func toggleOrder(_ id: String) {
        var o = order ?? []
        if let i = o.firstIndex(of: id) { o.remove(at: i) } else { o.append(id) }
        order = o
    }

    /// Un élément de droite ne sert qu'une fois : l'associer ailleurs libère sa paire précédente.
    public mutating func pair(_ left: String, with right: String) {
        var p = (pairs ?? [:]).filter { $0.value != right }
        p[left] = right
        pairs = p
    }
}

public struct Question: Decodable, Equatable, Sendable {
    public let index: Int
    public let interaction, prompt: String
    public let options, left, right: [Option]
    public var hints: [String]
    public let hintsTotal, timeLimitMs, remainingMs: Int
    public init(index: Int, interaction: String, prompt: String, options: [Option], left: [Option] = [], right: [Option] = [], hints: [String] = [], hintsTotal: Int = 3, timeLimitMs: Int = 20_000, remainingMs: Int = 20_000) {
        self.index = index; self.interaction = interaction; self.prompt = prompt; self.options = options; self.left = left; self.right = right
        self.hints = hints; self.hintsTotal = hintsTotal; self.timeLimitMs = timeLimitMs; self.remainingMs = remainingMs
    }
}

public struct Unlocked: Decodable, Identifiable, Sendable { public let code, name: String; public let xp: Int; public var id: String { code } }
public struct Level: Decodable, Sendable { public let level, xp, xpIntoLevel, xpForNext: Int }
public struct Outcome: Decodable, Sendable { public let xpGained, levelBefore: Int; public let level: Level; public let achievements: [Unlocked] }

public struct SessionResult: Decodable, Sendable {
    public let score, correct, answered, bestCombo: Int
    public let accuracy: Double
    public let perfect, xpCapped: Bool
    public let progression: Outcome
}

public struct Session: Decodable, Identifiable, Sendable {
    public let id, mode, status: String
    public let category: String?
    public let totalQuestions, answered, correct, score, combo: Int
    public let lives, remainingMs: Int?
    public let question: Question?
    public let result: SessionResult?
    public var active: Bool { status == "active" }
    public init(id: String, mode: String, status: String, totalQuestions: Int, question: Question?) {
        self.id = id; self.mode = mode; self.status = status; self.totalQuestions = totalQuestions; self.question = question
        category = nil; answered = 0; correct = 0; score = 0; combo = 0; lives = nil; remainingMs = nil; result = nil
    }
}

public struct AnswerResult: Decodable, Sendable {
    public let index, points: Int
    public let correct, timedOut: Bool
    public let solution: Answer
    public let explanation: String
    public let session: Session
    public init(index: Int, correct: Bool, solution: Answer, session: Session) {
        self.index = index; self.correct = correct; self.solution = solution; self.session = session
        points = 0; timedOut = false; explanation = ""
    }
}

public struct LeaderboardRow: Decodable, Identifiable, Sendable {
    public let rank, level, score: Int
    public let username, avatar: String
    public let country: String?
    public let isMe: Bool
    public var id: String { username }
}
public struct Leaderboard: Decodable, Sendable { public let items: [LeaderboardRow]; public let me: LeaderboardRow? }

public struct Achievement: Decodable, Identifiable, Sendable {
    public let code, name, description: String
    public let xp, progress, threshold: Int
    public let unlockedAt: String?
    public var id: String { code }
}

public struct Person: Decodable, Identifiable, Hashable, Sendable {
    public let id, username, avatar, relation: String
    public let level, rating: Int
}

public struct QueueStatus: Decodable, Sendable {
    public let status: String
    public let duelId: String?
    public init(status: String, duelId: String?) { self.status = status; self.duelId = duelId }
}

public struct DuelPlayer: Decodable, Sendable {
    public let username, avatar, division: String
    public let rating, score, correct: Int
    public let answered: Bool
}

public struct DuelRound: Decodable, Sendable {
    public let round, timeLimitMs, remainingMs, myPoints, opponentPoints: Int
    public let prompt, explanation: String
    public let options: [Option]
    public let myChoice, solution, opponentChoice: String?
    public init(round: Int, prompt: String, options: [Option], myChoice: String?) {
        self.round = round; self.prompt = prompt; self.options = options; self.myChoice = myChoice
        timeLimitMs = 12_000; remainingMs = 12_000; myPoints = 0; opponentPoints = 0; explanation = ""; solution = nil; opponentChoice = nil
    }
}

public struct DuelResult: Decodable, Sendable {
    public let outcome, reason: String
    public let ratingBefore, ratingDelta: Int?
    public let xp: Int
}

public struct Duel: Decodable, Identifiable, Sendable {
    public let id, kind, state: String
    public let seq, round, totalRounds, remainingMs: Int
    public let inviteCode: String?
    public let me, opponent: DuelPlayer?
    public let current: DuelRound?
    public let result: DuelResult?
    public var over: Bool { ["FINISHED", "CANCELLED", "EXPIRED", "ABANDONED", "DISPUTED"].contains(state) }
    public init(id: String, seq: Int, state: String, round: Int, current: DuelRound? = nil) {
        self.id = id; self.seq = seq; self.state = state; self.round = round; self.current = current
        kind = "casual"; totalRounds = 7; remainingMs = 10_000; inviteCode = nil; me = nil; opponent = nil; result = nil
    }
}

public struct DuelHistoryItem: Decodable, Identifiable, Sendable {
    public let id, opponent, opponentAvatar, outcome: String
    public let score, opponentScore: Int
    public let ratingDelta: Int?
}

public enum LiveEvent: Sendable { case connected, disconnected, duel(Duel), invitation(String), searchEnded }
