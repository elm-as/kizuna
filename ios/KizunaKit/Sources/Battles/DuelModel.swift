import Core
import Foundation
import Observation

@MainActor @Observable
public final class DuelModel {
    public private(set) var searching = false
    public private(set) var duel: Duel?
    public private(set) var invitation: String?
    public private(set) var history: [DuelHistoryItem]?
    public private(set) var connected = true
    /// Choix envoyé, pas encore confirmé par un instantané.
    public private(set) var pending: (round: Int, choice: String)?
    public private(set) var busy = false
    public private(set) var error: Error?
    public private(set) var searchEnded = false
    private let service: DuelService

    public init(service: DuelService) { self.service = service }

    /// Vit tant que l'écran est affiché ; l'annulation de la tâche ferme la liaison.
    public func listen() async {
        await sync()
        await loadHistory()
        for await event in service.events() { await handle(event) }
    }

    /// Repli : tant que le temps réel est coupé, on relit l'état toutes les deux secondes.
    public func pollWhileDisconnected() async {
        while !Task.isCancelled {
            try? await Task.sleep(for: .seconds(2))
            if !connected, searching || duel?.over == false { await sync() }
        }
    }

    func handle(_ e: LiveEvent) async {
        switch e {
        case .connected: connected = true; await sync()
        case .disconnected: connected = false
        case .searchEnded: searching = false; searchEnded = true
        case .invitation(let id): if duel == nil { invitation = id }
        case .duel(let d): apply(d)
        }
    }

    func apply(_ next: Duel) {
        if let now = duel {
            // Un message peut arriver en double, en retard ou concerner un ancien duel.
            if now.id == next.id, next.seq < now.seq { return }
            if now.id != next.id, !now.over, now.state != "WAITING" { return }
        }
        let ended = next.over && duel?.over != true
        duel = next
        searching = false; invitation = nil; searchEnded = false
        if pending?.round != next.round || next.current?.myChoice != nil { pending = nil }
        if ended { Task { await loadHistory() } }
    }

    func sync() async {
        // Un échec est sans gravité : la prochaine lecture ou la reconnexion rattrapera l'état.
        if let duel { if let d = try? await service.duel(id: duel.id) { apply(d) }; return }
        guard let q = try? await service.queue() else { return }
        if let id = q.duelId { if let d = try? await service.duel(id: id) { apply(d) } } else { searching = q.status == "searching" }
    }

    private func loadHistory() async { history = (try? await service.history()) ?? history ?? [] }

    private func act(_ work: () async throws -> Void) async {
        guard !busy else { return }
        busy = true; error = nil; searchEnded = false
        defer { busy = false }
        do { try await work() } catch { self.error = error }
    }

    public func search(_ kind: String) async { await act { try await service.search(kind: kind); searching = true; await sync() } }
    public func stopSearch() async { await act { try await service.stopSearch(); searching = false; await sync() } }
    public func invite(_ friend: String? = nil) async { await act { apply(try await service.invite(friend: friend)) } }
    public func join(_ code: String) async { await act { apply(try await service.join(code: code)) } }
    public func acceptInvitation() async { await act { guard let id = invitation else { return }; invitation = nil; apply(try await service.accept(id: id)) } }
    public func declineInvitation() async { await act { guard let id = invitation else { return }; invitation = nil; try await service.decline(id: id) } }
    public func cancelInvite() async { await act { if let duel { try await service.decline(id: duel.id) }; leave() } }
    public func forfeit() async { await act { if let duel { apply(try await service.forfeit(id: duel.id)) } } }
    public func rematch() async { await act { if let duel { self.duel = try await service.rematch(id: duel.id) } } }
    public func leave() { duel = nil; pending = nil; error = nil }

    public func answer(_ choice: String) async {
        guard let d = duel, let r = d.current, d.state == "IN_PROGRESS", r.myChoice == nil, pending == nil else { return }
        pending = (d.round, choice); error = nil
        do { apply(try await service.answer(duel: d.id, round: d.round, choice: choice)) } catch {
            pending = nil
            // « Manche fermée » n'est pas une panne : l'instantané suivant dira ce qui s'est passé.
            if (error as? APIError)?.code != "round_closed" { self.error = error }
        }
    }
}
