import Core
import DesignSystem
import SwiftUI

@MainActor @Observable
final class HomeModel {
    private(set) var content: Load<(home: HomeContent, stale: Bool)> = .loading
    private let service: QuizService
    init(service: QuizService) { self.service = service }
    func refresh() async {
        do { content = .ready(try await service.home()) }
        catch is CancellationError {}
        catch { if content.value == nil { content = .failed(error) } }
    }
}

public struct HomeView: View {
    @State private var model: HomeModel
    private let onMode: (QuizMode) -> Void, onResume: (String) -> Void, onDuels: () -> Void, onRanking: () -> Void
    /// Change après chaque partie, pour relire la progression.
    private let refreshKey: Int

    public init(service: QuizService, refreshKey: Int, onMode: @escaping (QuizMode) -> Void, onResume: @escaping (String) -> Void, onDuels: @escaping () -> Void, onRanking: @escaping () -> Void) {
        _model = State(initialValue: HomeModel(service: service))
        self.refreshKey = refreshKey; self.onMode = onMode; self.onResume = onResume; self.onDuels = onDuels; self.onRanking = onRanking
    }

    public var body: some View {
        Group {
            switch model.content {
            case .loading: LoadingView()
            case .failed(let e): ErrorView(e) { Task { await model.refresh() } }
            case .ready(let c):
                Page(maxWidth: 960) {
                    if c.stale { Notice(L("offline")) }
                    header(c.home.progress)
                    ForEach(Array(c.home.sections.enumerated()), id: \.offset) { _, s in section(s) }
                }
                .refreshable { await model.refresh() }
            }
        }
        .task(id: refreshKey) { await model.refresh() }
    }

    private func header(_ p: PlayerProgress) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .bottom, spacing: 20) {
                VStack(alignment: .leading, spacing: 6) {
                    Text(L("level_n", p.level)).font(.display(28))
                    Meter(Double(p.xpIntoLevel) / Double(max(p.xpForNext, 1)))
                    Text(L("xp_progress", p.xpIntoLevel, p.xpForNext)).font(.footnote).foregroundStyle(Palette.muted)
                }
                VStack(alignment: .trailing) {
                    Text("\(p.streak.current)").font(.display(40, relativeTo: .largeTitle)).foregroundStyle(p.streak.playedToday ? Palette.spot : Palette.muted)
                    Text(L("days_streak")).font(.footnote)
                }
                .accessibilityElement(children: .combine)
            }
            if p.streak.current > 0, !p.streak.playedToday { Text(L("streak_todo")).font(.subheadline.bold()).foregroundStyle(Palette.spot) }
        }
    }

    @ViewBuilder private func section(_ s: HomeSection) -> some View {
        switch s {
        case .daily(let m):
            Panel(.yellow, tone: true, padding: 20) {
                Text(m.name).font(.display(34, relativeTo: .largeTitle))
                Text(m.played ? L("daily_done") : m.description)
                if !m.played { Button(L("play")) { onMode(m) }.buttonStyle(.primary).frame(maxWidth: 240).padding(.top, 12) }
            }
        case .resume(let s):
            tappable({ onResume(s.id) }) { Panel { Text(L("resume")).font(.title3.bold()); Text(L("resume_detail", s.correct, s.score)) } }
        case .quick(let m): mode(m, .mint)
        case .duel(let d):
            tappable(onDuels) {
                Panel(.pink, tone: true) { Text(L("find_duel")).font(.display(22, relativeTo: .title2)); Text(L("duel_pitch")); Text("\(d.division), \(d.rating)").font(.subheadline.bold()) }
            }
        case .ranking(let b):
            tappable(onRanking) {
                Panel {
                    Text(L("week_top")).font(.title3.bold())
                    ForEach(b.items) { r in
                        HStack(spacing: 12) {
                            Text("\(r.rank)").font(.body.bold()); Avatar(r.avatar, size: 32)
                            Text(r.username).fontWeight(r.isMe ? .bold : nil); Spacer(); Text("\(r.score)").font(.body.bold())
                        }
                        .padding(.top, 8)
                    }
                }
            }
        case .modes(let all):
            SectionTitle(L("all_modes"))
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 260), spacing: 12, alignment: .top)], spacing: 12) {
                ForEach(Array(all.filter { $0.code != "quick" && $0.challenge != "daily" }.enumerated()), id: \.element.id) { i, m in mode(m, [Stock.sky, .mint, .pink, .yellow][i % 4]) }
            }
        case .unknown: EmptyView()
        }
    }

    private func mode(_ m: QuizMode, _ stock: Stock) -> some View {
        tappable({ onMode(m) }) { Panel(stock) { Text(m.name).font(.title3.bold()); Text(m.played ? L("played") : m.description).font(.subheadline).multilineTextAlignment(.leading) } }
            .disabled(m.played)
    }
    private func tappable<C: View>(_ action: @escaping () -> Void, @ViewBuilder _ label: () -> C) -> some View { Button(action: action, label: label).buttonStyle(.plain) }
}
