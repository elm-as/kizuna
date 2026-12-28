import Core
import Foundation
import Observation

public enum QuizEntry: Identifiable, Hashable, Sendable {
    case mode(String, challenge: Bool), resume(String)
    public var id: Self { self }
}

@MainActor @Observable
public final class QuizModel {
    public enum Stage {
        case loading, setup([QuizCategory]), asking(Question), verdict(Question, given: Answer?, AnswerResult), finished(Session), failed(Error)
    }

    public private(set) var stage = Stage.loading
    public private(set) var session: Session?
    public private(set) var draft = Answer()
    public private(set) var sending = false
    /// Échec d'une action en cours de partie : la question reste affichée.
    public private(set) var error: Error?
    public private(set) var reported = false
    private let service: QuizService
    private let entry: QuizEntry
    private var category: String?

    public init(service: QuizService, entry: QuizEntry) { self.service = service; self.entry = entry }

    public func open() async {
        stage = .loading
        do {
            switch entry {
            case .resume(let id): show(try await service.next(session: id))
            case .mode(let code, challenge: true): show(try await service.start(mode: code, category: nil))
            case .mode(_, challenge: false): stage = .setup(try await service.categories().filter { $0.questions > 0 })
            }
        } catch { stage = .failed(error) }
    }

    public func start(_ category: String?) async {
        self.category = category
        let code: String
        if case .mode(let c, _) = entry { code = c } else { code = session?.mode ?? "quick" }
        stage = .loading
        do { show(try await service.start(mode: code, category: category)) } catch { stage = .failed(error) }
    }
    public func replay() async { await start(category) }

    private func show(_ s: Session) {
        session = s; draft = Answer(); sending = false; error = nil; reported = false
        if s.active, let q = s.question { stage = .asking(q) } else { stage = .finished(s) }
    }

    public func edit(_ change: (inout Answer) -> Void) { if !sending { change(&draft) } }

    /// Un choix unique s'envoie d'un seul geste : le chronomètre tourne.
    public func choose(_ option: String) async {
        guard !sending else { return }
        draft = Answer(choice: option)
        await send(draft)
    }
    public func submit() async { await send(draft) }
    public func skip() async { await send(nil) }
    /// Temps écoulé : une réponse déjà composée est envoyée, le serveur jugera si elle est arrivée à temps.
    public func timeUp() async {
        guard case .asking(let q) = stage else { return }
        await send(draft.isComplete(for: q) ? draft : nil)
    }

    private func send(_ answer: Answer?) async {
        guard case .asking(let q) = stage, let session, !sending else { return }
        sending = true; error = nil
        defer { sending = false }
        do {
            let r = try await service.answer(session: session.id, index: q.index, answer: answer)
            self.session = r.session
            stage = .verdict(q, given: answer, r)
        } catch { self.error = error }
    }

    public func next() async {
        guard let session else { return }
        if !session.active { return show(session) }
        do { show(try await service.next(session: session.id)) } catch { self.error = error }
    }

    public func hint() async {
        guard case .asking(let q) = stage, let session else { return }
        do {
            let s = try await service.hint(session: session.id, index: q.index, known: q.hints.count)
            // La personne a pu répondre entre-temps.
            guard case .asking(var now) = stage, let fresh = s.question, fresh.index == now.index else { return }
            now.hints = fresh.hints
            stage = .asking(now)
        } catch { self.error = error }
    }

    public func report(_ reason: String) async {
        guard case .verdict(let q, _, _) = stage, let session else { return }
        do { try await service.reportQuestion(session: session.id, index: q.index, reason: reason); reported = true } catch { self.error = error }
    }

    public func quit() async { if let session, session.active { try? await service.abandon(session: session.id) } }
    public var playing: Bool { switch stage { case .asking: true; case .verdict: session?.active == true; default: false } }
}
