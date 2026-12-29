import Core
import DesignSystem
import SwiftUI

public struct RankingView: View {
    private struct Filter: Hashable { var board = "xp", period = "week", scope = "global" }
    private let service: QuizService
    @State private var filter = Filter()
    @State private var rows: Load<Leaderboard> = .loading
    @State private var attempt = 0
    public init(service: QuizService) { self.service = service }

    public var body: some View {
        Page {
            Text(L("tab_ranking")).font(.display(28)).accessibilityAddTraits(.isHeader)
            picker($filter.board, [("xp", "board_xp"), ("duel", "board_duel"), ("quiz", "board_quiz")])
            // La cote des duels n'a pas de version hebdomadaire.
            if filter.board != "duel" { picker($filter.period, [("week", "period_week"), ("month", "period_month"), ("all", "period_all")]) }
            picker($filter.scope, [("global", "scope_global"), ("country", "scope_country"), ("friends", "scope_friends")])
            switch rows {
            case .loading: LoadingView()
            case .failed(let e): ErrorView(e) { attempt += 1 }
            case .ready(let b):
                if b.items.isEmpty { Text(L("ranking_empty")).foregroundStyle(Palette.muted) }
                LazyVStack(spacing: 0) { ForEach(b.items) { row($0) } }
                if let me = b.me, !b.items.contains(where: \.isMe) { row(me) }
            }
        }
        // Changer de filtre annule la requête précédente : une réponse lente n'écrase pas la nouvelle.
        .task(id: "\(filter.board)/\(filter.period)/\(filter.scope)/\(attempt)") {
            rows = .loading
            do { rows = .ready(try await service.leaderboard(board: filter.board, period: filter.board == "duel" ? "all" : filter.period, scope: filter.scope)) }
            catch { if !Task.isCancelled { rows = .failed(error) } }
        }
    }

    private func picker(_ value: Binding<String>, _ options: [(String, String)]) -> some View {
        Picker("", selection: value) { ForEach(options, id: \.0) { Text(L($0.1)).tag($0.0) } }.pickerStyle(.segmented).labelsHidden()
    }

    private func row(_ r: LeaderboardRow) -> some View {
        HStack(spacing: 12) {
            Text("\(r.rank)").font(r.rank <= 3 ? .display(22, relativeTo: .title2) : .headline).frame(minWidth: 36, alignment: .leading)
            Avatar(r.avatar, size: r.rank <= 3 ? 56 : 44, lit: r.rank == 1)
            VStack(alignment: .leading) { Text(r.username).font(.headline); Text([L("level_n", r.level), r.country].compactMap { $0 }.joined(separator: ", ")).font(.footnote).foregroundStyle(r.isMe ? Stock.picked.ink : Palette.muted) }
            Spacer()
            Text("\(r.score)").font(.title3.bold())
        }
        .padding(.horizontal, 8).padding(.vertical, 10)
        .foregroundStyle(r.isMe ? Stock.picked.ink : Palette.ink).background(r.isMe ? Stock.picked.paper : Color.clear)
        .accessibilityElement(children: .combine)
    }
}
