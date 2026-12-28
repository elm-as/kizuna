import Core
import DesignSystem
import SwiftUI

public struct QuizView: View {
    @State private var model: QuizModel
    @State private var leaving = false
    @State private var reporting = false
    @State private var picked: String?
    private let onExit: () -> Void

    public init(service: QuizService, entry: QuizEntry, onExit: @escaping () -> Void) {
        _model = State(initialValue: QuizModel(service: service, entry: entry))
        self.onExit = onExit
    }

    public var body: some View {
        NavigationStack {
            content
                .toolbar { ToolbarItem(placement: .cancellationAction) { Button(L("close")) { if model.playing { leaving = true } else { onExit() } } } }
                .navigationBarTitleDisplayMode(.inline)
        }
        .task { await model.open() }
        .sensoryFeedback(trigger: verdictMark) { _, now in now == 0 ? nil : now > 0 ? .success : .error }
        .confirmationDialog(L("quit_title"), isPresented: $leaving, titleVisibility: .visible) {
            Button(L("quit"), role: .destructive) { Task { await model.quit(); onExit() } }
            Button(L("stay"), role: .cancel) {}
        } message: { Text(L("quit_body")) }
    }

    @ViewBuilder private var content: some View {
        switch model.stage {
        case .loading: LoadingView()
        case .failed(let e): ErrorView(e) { run { await model.open() } }
        case .setup(let categories): setup(categories)
        case .asking(let q):
            Page {
                header(q)
                TimerBar(remaining: min(q.remainingMs, model.session?.remainingMs ?? .max), total: q.timeLimitMs) { run { await model.timeUp() } }
                    .id("\(model.session?.id ?? "")/\(q.index)")
                if let e = model.error { Notice(errorText(e), .pink) }
                question(q)
            }
        case .verdict(let q, let given, let r):
            Page {
                header(q)
                if let e = model.error { Notice(errorText(e), .pink) }
                verdict(q, given, r)
            }
        case .finished(let s): results(s)
        }
    }

    /// 0 hors correction ; sinon le numéro de la question, négatif si la réponse est fausse.
    private var verdictMark: Int {
        guard case .verdict(let q, _, let r) = model.stage else { return 0 }
        return r.correct ? q.index + 1 : -(q.index + 1)
    }

    private func run(_ work: @escaping () async -> Void) { Task { await work() } }

    private func setup(_ categories: [QuizCategory]) -> some View {
        Page(maxWidth: 800) {
            Text(L("choose_category")).font(.display(28)).accessibilityAddTraits(.isHeader)
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 150), spacing: 12)], spacing: 12) {
                tile(L("any_category"), .yellow, nil)
                ForEach(Array(categories.enumerated()), id: \.element.id) { i, c in tile(c.name, [Stock.pink, .sky, .mint][i % 3], c.id) }
            }
        }
    }
    private func tile(_ name: String, _ stock: Stock, _ id: String?) -> some View {
        Button { run { await model.start(id) } } label: { Panel(stock, tone: id == nil) { Text(name).font(.title3.bold()).frame(minHeight: 56, alignment: .topLeading) } }.buttonStyle(.plain)
    }

    private func header(_ q: Question) -> some View {
        HStack(spacing: 16) {
            Text(model.session.map { $0.totalQuestions > 0 ? L("question_of", q.index + 1, $0.totalQuestions) : L("question_n", q.index + 1) } ?? "").font(.headline)
            Spacer()
            if let l = model.session?.lives { Text(L("lives", l)).font(.subheadline.bold()) }
            if let c = model.session?.combo, c > 1 { Text(L("combo", c)).font(.subheadline.bold()).foregroundStyle(Palette.spot) }
            Text("\(model.session?.score ?? 0)").font(.display(22, relativeTo: .title2))
        }
    }

    @ViewBuilder private func question(_ q: Question) -> some View {
        Text(q.prompt).font(.title3.bold()).padding(.vertical, 8)
        ForEach(Array(q.hints.enumerated()), id: \.offset) { i, h in
            VStack(alignment: .leading) { Text(L("hint_n", i + 1)).font(.footnote).foregroundStyle(Palette.muted); Text(h) }.accessibilityElement(children: .combine)
        }
        switch q.interaction {
        case "ordering": ordering(q)
        case "matching": matching(q)
        case "text":
            TextField(L("your_answer"), text: Binding(get: { model.draft.text ?? "" }, set: { t in model.edit { $0.text = String(t.prefix(200)) } }))
                .autocorrectionDisabled().submitLabel(.done).onSubmit { if model.draft.isComplete(for: q) { run { await model.submit() } } }.modifier(FieldStyle())
        default:
            ForEach(q.options) { o in option(o.label, model.draft.choice == o.id ? .sky : .plain) { run { await model.choose(o.id) } } }
        }
        if ["ordering", "matching", "text"].contains(q.interaction) {
            Button(L("validate")) { run { await model.submit() } }.buttonStyle(.primary).disabled(!model.draft.isComplete(for: q) || model.sending)
        }
        HStack(spacing: 24) {
            if q.hints.count < q.hintsTotal { Button(L("hint")) { run { await model.hint() } } }
            Button(L("skip")) { run { await model.skip() } }
        }
        .frame(minHeight: 44)
    }

    private func option(_ label: String, _ stock: Stock, value: String = "", action: @escaping () -> Void) -> some View {
        Button(action: action) { Panel(stock) { Text(label).font(.headline).multilineTextAlignment(.leading) } }.buttonStyle(.plain).accessibilityValue(value)
    }

    @ViewBuilder private func ordering(_ q: Question) -> some View {
        Text(L("order_help")).foregroundStyle(Palette.muted)
        ForEach(q.options) { o in
            let at = model.draft.order?.firstIndex(of: o.id)
            option(at.map { "\($0 + 1). \(o.label)" } ?? o.label, at == nil ? .plain : .sky, value: at.map { L("position_n", $0 + 1) } ?? "") { model.edit { $0.toggleOrder(o.id) } }
        }
        Button(L("restart")) { model.edit { $0.order = nil } }.disabled(model.draft.order?.isEmpty ?? true)
    }

    @ViewBuilder private func matching(_ q: Question) -> some View {
        let pairs = model.draft.pairs ?? [:]
        let tints: [Stock] = [.yellow, .sky, .pink, .mint, .yellow]
        Text(L("match_help")).foregroundStyle(Palette.muted)
        HStack(alignment: .top, spacing: 10) {
            VStack(spacing: 10) {
                // Le numéro double la couleur : l'association reste lisible sans distinguer les teintes.
                ForEach(Array(q.left.enumerated()), id: \.element.id) { i, o in
                    let mate = q.right.first { $0.id == pairs[o.id] }
                    option(mate == nil ? o.label : "\(i + 1). \(o.label)", picked == o.id ? .picked : mate == nil ? .plain : tints[i % 5], value: mate.map { L("paired_with", $0.label) } ?? "") { picked = o.id }
                }
            }
            VStack(spacing: 10) {
                ForEach(q.right) { o in
                    let owner = q.left.firstIndex { pairs[$0.id] == o.id }
                    option(owner.map { "\($0 + 1). \(o.label)" } ?? o.label, owner.map { tints[$0 % 5] } ?? .plain, value: owner.map { L("paired_with", q.left[$0].label) } ?? "") {
                        guard let l = picked else { return }
                        model.edit { $0.pair(l, with: o.id) }
                        picked = q.left.first { $0.id != l && pairs[$0.id] == nil }?.id
                    }
                }
            }
        }
        .onChange(of: q.index) { picked = nil }
    }

    private func describe(_ a: Answer, _ q: Question) -> String {
        func name(_ list: [Option], _ id: String?) -> String { list.first { $0.id == id }?.label ?? "" }
        switch q.interaction {
        case "ordering": return (a.order ?? []).map { name(q.options, $0) }.joined(separator: " → ")
        case "matching": return q.left.map { "\($0.label) : \(name(q.right, a.pairs?[$0.id]))" }.joined(separator: "\n")
        case "text": return a.text ?? ""
        default: return name(q.options, a.choice)
        }
    }

    @ViewBuilder private func verdict(_ q: Question, _ given: Answer?, _ r: AnswerResult) -> some View {
        let title = L(r.correct ? "correct" : r.timedOut ? "time_up" : "wrong")
        Panel(r.correct ? .mint : .pink, tone: true, padding: 20) {
            Text(title).font(.display(28))
            if r.correct { Text(L("points_won", r.points)).font(.title3.bold()) }
        }
        .onAppear { AccessibilityNotification.Announcement(title).post() }
        Text(q.prompt).font(.headline)
        if q.interaction == "choice" || q.interaction == "boolean" {
            ForEach(q.options) { o in
                let good = o.id == r.solution.choice, mine = o.id == given?.choice
                Panel(good ? .mint : mine ? .pink : .plain) {
                    Text(o.label).font(.headline)
                    if good || mine { Text(L(good ? "correct" : "your_answer")).font(.footnote) }
                }
                .accessibilityElement(children: .combine)
            }
        } else { Text(L("the_answer", describe(r.solution, q))).font(.headline) }
        Text(r.explanation)
        Button(L(r.session.active ? "next" : "see_result")) { run { await model.next() } }.buttonStyle(.primary)
        if model.reported { Text(L("reported")).foregroundStyle(Palette.muted) } else {
            Button(L("report")) { reporting = true }.frame(minHeight: 44)
                .confirmationDialog(L("report"), isPresented: $reporting, titleVisibility: .visible) {
                    Button(L("report_wrong")) { run { await model.report("wrong_answer") } }
                    Button(L("report_ambiguous")) { run { await model.report("ambiguous") } }
                    Button(L("report_typo")) { run { await model.report("typo") } }
                }
        }
    }

    private func results(_ s: Session) -> some View {
        Page {
            Panel(s.result?.perfect == true ? .yellow : .sky, tone: true, padding: 24) {
                Text(L(s.result?.perfect == true ? "perfect" : "finished")).font(.display(28))
                Text("\(s.score)").font(.display(56, relativeTo: .largeTitle))
            }
            if let r = s.result {
                HStack(alignment: .top) {
                    Stat(L("right_answers"), "\(r.correct)/\(r.answered)")
                    Stat(L("accuracy"), r.accuracy.formatted(.percent.precision(.fractionLength(0))))
                    Stat(L("best_combo"), "\(r.bestCombo)")
                }
                let p = r.progression
                Text(L("xp_gained", p.xpGained)).font(.display(22, relativeTo: .title2)).foregroundStyle(Palette.spot)
                Meter(Double(p.level.xpIntoLevel) / Double(max(p.level.xpForNext, 1)))
                Text(p.level.level > p.levelBefore ? L("level_up", p.level.level) : L("xp_progress", p.level.xpIntoLevel, p.level.xpForNext)).font(.subheadline.bold())
                if r.xpCapped { Text(L("xp_capped")).foregroundStyle(Palette.muted) }
                ForEach(p.achievements) { a in Panel(.yellow) { Text(L("unlocked")).font(.footnote); Text(a.name).font(.title3.bold()); Text(L("xp_gained", a.xp)) } }
            }
            if s.mode != "daily" && s.mode != "weekly" { Button(L("again")) { run { await model.replay() } }.buttonStyle(.primary) }
            Button(L("go_home"), action: onExit).buttonStyle(.secondary)
        }
    }
}
