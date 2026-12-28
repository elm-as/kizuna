@testable import Battles
import Core
@testable import Quiz
import XCTest

private let options = [Option(id: "o1", label: "A"), Option(id: "o2", label: "B")]
private func session(_ i: Int?, _ interaction: String = "choice") -> Session {
    Session(id: "s", mode: "quick", status: i == nil ? "completed" : "active", totalQuestions: 2, question: i.map { Question(index: $0, interaction: interaction, prompt: "?", options: options, hints: ["h1"]) })
}

private actor FakeQuiz: QuizService {
    var sent: [Answer?] = []
    var failing = false
    let interaction: String
    init(_ interaction: String = "choice") { self.interaction = interaction }
    func fail(_ v: Bool) { failing = v }
    func home() async throws -> (home: HomeContent, stale: Bool) { throw NetworkError() }
    func leaderboard(board: String, period: String, scope: String) async throws -> Leaderboard { throw NetworkError() }
    func categories() async throws -> [QuizCategory] { [QuizCategory(id: "a", name: "A", questions: 3), QuizCategory(id: "vide", name: "V", questions: 0)] }
    func start(mode: String, category: String?) async throws -> Session { session(0, interaction) }
    func next(session id: String) async throws -> Session { session(1, interaction) }
    func answer(session id: String, index: Int, answer: Answer?) async throws -> AnswerResult {
        try await Task.sleep(for: .milliseconds(20))
        if failing { throw NetworkError() }
        sent.append(answer)
        return AnswerResult(index: index, correct: true, solution: Answer(choice: "o1"), session: session(index == 1 ? nil : index))
    }
    func hint(session id: String, index: Int, known: Int) async throws -> Session { session(index, interaction) }
    func abandon(session: String) async throws {}
    func reportQuestion(session: String, index: Int, reason: String) async throws {}
}

@MainActor
final class QuizModelTests: XCTestCase {
    func testEmptyCategoriesAreHidden() async {
        let m = QuizModel(service: FakeQuiz(), entry: .mode("quick", challenge: false))
        await m.open()
        guard case .setup(let c) = m.stage else { return XCTFail() }
        XCTAssertEqual(c.map(\.id), ["a"])
    }

    func testFullGame() async {
        let m = QuizModel(service: FakeQuiz(), entry: .mode("quick", challenge: false))
        await m.start(nil); await m.choose("o1"); await m.next()
        guard case .asking(let q) = m.stage else { return XCTFail() }
        XCTAssertEqual(q.index, 1)
        await m.choose("o2"); await m.next()
        guard case .finished = m.stage else { return XCTFail() }
    }

    func testDoubleTapSendsOneAnswer() async {
        let fake = FakeQuiz(), m = QuizModel(service: fake, entry: .mode("quick", challenge: false))
        await m.start(nil)
        async let a: Void = m.choose("o1"), b: Void = m.choose("o2")
        _ = await (a, b)
        let sent = await fake.sent
        XCTAssertEqual(sent.count, 1)
    }

    func testOutageKeepsTheQuestion() async {
        let fake = FakeQuiz(), m = QuizModel(service: fake, entry: .mode("quick", challenge: false))
        await m.start(nil); await fake.fail(true); await m.choose("o1")
        XCTAssertNotNil(m.error)
        XCTAssertEqual(m.draft.choice, "o1")
        await fake.fail(false); await m.submit()
        guard case .verdict = m.stage else { return XCTFail() }
    }

    func testTimeUpDropsAnIncompleteAnswer() async {
        let fake = FakeQuiz("ordering"), m = QuizModel(service: fake, entry: .mode("quick", challenge: false))
        await m.start(nil); m.edit { $0.toggleOrder("o1") }; await m.timeUp()
        let sent = await fake.sent
        XCTAssertEqual(sent, [nil])
    }
}

private final class FakeDuels: DuelService, @unchecked Sendable {
    var onServer: Duel?
    var answers: [String] = []
    func events() -> AsyncStream<LiveEvent> { AsyncStream { $0.finish() } }
    func queue() async throws -> QueueStatus { QueueStatus(status: "idle", duelId: onServer?.id) }
    func search(kind: String) async throws {}
    func stopSearch() async throws {}
    func invite(friend: String?) async throws -> Duel { make(1, "WAITING", 0) }
    func join(code: String) async throws -> Duel { make(1) }
    func accept(id: String) async throws -> Duel { make(1) }
    func decline(id: String) async throws {}
    func duel(id: String) async throws -> Duel { onServer! }
    func answer(duel: String, round: Int, choice: String) async throws -> Duel { answers.append(choice); throw APIError(status: 409, code: "round_closed") }
    func forfeit(id: String) async throws -> Duel { make(9, "ABANDONED") }
    func rematch(id: String) async throws -> Duel { make(1, "WAITING", 0) }
    func history() async throws -> [DuelHistoryItem] { [] }
}
private func make(_ seq: Int, _ state: String = "IN_PROGRESS", _ round: Int = 1, id: String = "d") -> Duel {
    Duel(id: id, seq: seq, state: state, round: round, current: DuelRound(round: round, prompt: "?", options: options, myChoice: nil))
}

@MainActor
final class DuelModelTests: XCTestCase {
    func testStaleAndForeignSnapshotsAreIgnored() {
        let m = DuelModel(service: FakeDuels())
        m.apply(make(5, "IN_PROGRESS", 2)); m.apply(make(3)); m.apply(make(99, id: "autre"))
        XCTAssertEqual(m.duel?.id, "d")
        XCTAssertEqual(m.duel?.seq, 5)
    }

    func testRunningDuelIsRestored() async {
        let fake = FakeDuels(); fake.onServer = make(4)
        let m = DuelModel(service: fake)
        await m.sync()
        XCTAssertEqual(m.duel?.seq, 4)
    }

    func testClosedRoundIsNotAnError() async {
        let m = DuelModel(service: FakeDuels())
        m.apply(make(1)); await m.answer("o1")
        XCTAssertNil(m.error)
        XCTAssertNil(m.pending)
    }

    func testInvitationDoesNotInterrupt() async {
        let m = DuelModel(service: FakeDuels())
        m.apply(make(1)); await m.handle(.invitation("x"))
        XCTAssertNil(m.invitation)
    }
}
