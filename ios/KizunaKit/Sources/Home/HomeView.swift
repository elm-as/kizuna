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
    @Environment(\.horizontalSizeClass) private var width
    @Environment(\.dynamicTypeSize) private var typeSize
    private var wide: Bool { width == .regular }
    private var hugeText: Bool { typeSize.isAccessibilitySize }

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
                    board(c.home.sections)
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
                    Text("\(p.streak.current)").font(.display(40, relativeTo: .largeTitle)).foregroundStyle(p.streak.playedToday ? Palette.ink : Palette.muted)
                    Text(L("days_streak")).font(.footnote)
                }
                .accessibilityElement(children: .combine)
            }
            if p.streak.current > 0, !p.streak.playedToday { Text(L("streak_todo")).font(.subheadline.bold()).foregroundStyle(Palette.spot) }
        }
    }

    // Le serveur choisit les blocs et leur ordre ; les cases voisines s'emboîtent comme sur une planche.

    private static let lean: CGFloat = 26

    @ViewBuilder private func board(_ sections: [HomeSection]) -> some View {
        let quick = findQuick(sections), duel = findDuel(sections)
        let hasDaily = sections.contains { isDaily($0) }
        let tiles = sections.firstIndex { isTile($0) }
        ForEach(Array(sections.enumerated()), id: \.offset) { i, s in
            // Une case ne se penche que si celle du dessus se penche.
            let drop = !wide && i > 0 && leans(sections[i - 1]) ? Self.lean : 0
            switch s {
            case .daily(let m):
                if wide, let quick, let duel {
                    HStack(spacing: 12) {
                        daily(m, Slant())
                        HStack(spacing: 12) { duelTile(duel, Slant()); quickTile(quick, Slant()) }
                    }
                    .fixedSize(horizontal: false, vertical: true)
                } else { daily(m, Slant(bottomRight: Self.lean)) }
            case .resume(let session): resume(session, drop)
            case .quick, .duel: if i == tiles, !(wide && hasDaily && quick != nil && duel != nil) { neighbours(quick, duel, drop) }
            case .ranking(let b): leaders(b)
            case .modes(let all): modes(all)
            case .unknown: EmptyView()
            }
        }
    }

    private func findQuick(_ sections: [HomeSection]) -> QuizMode? {
        for case .quick(let m) in sections { return m }
        return nil
    }
    private func findDuel(_ sections: [HomeSection]) -> DuelSummaryCard? {
        for case .duel(let d) in sections { return d }
        return nil
    }
    private func isDaily(_ s: HomeSection) -> Bool { switch s { case .daily: true; default: false } }
    private func isTile(_ s: HomeSection) -> Bool { switch s { case .quick, .duel: true; default: false } }
    private func leans(_ s: HomeSection) -> Bool { switch s { case .daily, .resume: true; default: false } }

    private func daily(_ m: QuizMode, _ slant: Slant) -> some View {
        ArtPanel("defi", minHeight: 340, slant: slant, crop: UnitPoint(x: 0.8, y: 0.3)) {
            VStack(alignment: .leading, spacing: 8) {
                Caption(m.name, font: .display(28))
                Caption(m.played ? L("daily_done") : m.description)
            }
            .padding(EdgeInsets(top: 12, leading: 12, bottom: m.played ? 12 : 100, trailing: 0))
            .pinned(.topLeading, width: hugeText ? 0.94 : 0.54)
            if !m.played {
                Button(L("play")) { onMode(m) }.buttonStyle(.onArt)
                    .padding(EdgeInsets(top: 0, leading: 12, bottom: 18, trailing: 0))
                    .pinned(.bottomLeading, width: 0.46)
            }
        }
    }

    private func resume(_ s: Session, _ drop: CGFloat) -> some View {
        tappable({ onResume(s.id) }) {
            Panel(slant: Slant(topLeft: drop, bottomRight: wide ? 0 : Self.lean), top: drop) { Text(L("resume")).font(.title3.bold()); Text(L("resume_detail", s.correct, s.score)) }
        }
        .rise(drop)
    }

    /// Duel et partie rapide, côte à côte ; l'une sous l'autre si les caractères sont très grands.
    @ViewBuilder private func neighbours(_ quick: QuizMode?, _ duel: DuelSummaryCard?, _ drop: CGFloat) -> some View {
        if let quick, let duel, !hugeText {
            // Le haut suit la pente du bas de la case précédente : la gouttière garde partout la même largeur.
            HStack(spacing: 10) {
                duelTile(duel, Slant(topLeft: drop, topRight: drop / 2))
                quickTile(quick, Slant(topLeft: drop / 2))
            }
            .fixedSize(horizontal: false, vertical: true)
            .rise(drop)
        } else {
            if let duel { duelTile(duel, Slant(topLeft: drop)).rise(drop) }
            if let quick { quickTile(quick, Slant(topLeft: duel == nil ? drop : 0)).rise(duel == nil ? drop : 0) }
        }
    }

    private func duelTile(_ d: DuelSummaryCard, _ slant: Slant) -> some View {
        tile("duel", L("find_duel"), "\(d.division), \(d.rating)", slant, UnitPoint(x: 0.5, y: 0.4), action: onDuels)
    }
    private func quickTile(_ m: QuizMode, _ slant: Slant) -> some View {
        tile("rapide", m.name, m.description, slant, UnitPoint(x: 0.8, y: 0.5)) { onMode(m) }
    }
    private func tile(_ art: String, _ title: String, _ detail: String, _ slant: Slant, _ crop: UnitPoint, action: @escaping () -> Void) -> some View {
        tappable(action) {
            ArtPanel(art, minHeight: 226, slant: slant, crop: crop) {
                VStack(alignment: .leading, spacing: -3) {
                    Caption(title, font: .display(17, relativeTo: .headline))
                    Caption(detail, font: .footnote.weight(.medium)).padding(.leading, 8)
                }
                .padding(EdgeInsets(top: 100, leading: 10, bottom: 12, trailing: 6))
                .pinned(.bottomLeading)
            }
        }
    }

    private func leaders(_ b: Leaderboard) -> some View {
        tappable(onRanking) {
            Panel {
                Text(L("week_top")).font(.title3.bold())
                ForEach(b.items) { r in
                    HStack(spacing: 12) {
                        Text("\(r.rank)").font(.body.bold()).frame(minWidth: 20, alignment: .leading)
                        Avatar(r.avatar, size: 36, lit: r.rank == 1)
                        Text(r.username).fontWeight(r.isMe ? .bold : nil); Spacer(); Text("\(r.score)").font(.body.bold())
                    }
                    .padding(.horizontal, 6).padding(.vertical, 4)
                    .foregroundStyle(r.isMe ? Stock.picked.ink : Palette.ink).background(r.isMe ? Stock.picked.paper : Color.clear)
                    .padding(.top, 4)
                }
            }
        }
    }

    @ViewBuilder private func modes(_ all: [QuizMode]) -> some View {
        SectionTitle(L("all_modes"))
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 260), spacing: 12, alignment: .top)], spacing: 12) {
            ForEach(Array(all.filter { $0.code != "quick" && $0.challenge != "daily" }.enumerated()), id: \.element.id) { i, m in
                tappable({ onMode(m) }) {
                    Panel(m.played ? .quiet : .plain, tone: i % 3 == 0 && !m.played) { Text(m.name).font(.title3.bold()); Text(m.played ? L("played") : m.description).font(.subheadline) }
                }
                .disabled(m.played)
            }
        }
    }
    private func tappable<C: View>(_ action: @escaping () -> Void, @ViewBuilder _ label: () -> C) -> some View { Button(action: action, label: label).buttonStyle(.panel) }
}
