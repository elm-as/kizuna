import Core
import DesignSystem
import SwiftUI

public struct DuelView: View {
    @State private var model: DuelModel
    @State private var code = ""
    @State private var leaving = false
    @Binding private var challenge: String?

    /// `challenge` : pseudo d'un ami à défier, remis à zéro une fois l'invitation partie.
    public init(service: DuelService, challenge: Binding<String?>) { _model = State(initialValue: DuelModel(service: service)); _challenge = challenge }

    public var body: some View {
        Page {
            if !model.connected, model.searching || model.duel?.over == false { Notice(L("reconnecting")) }
            if let e = model.error { Notice(errorText(e)) }
            if let d = model.duel {
                if d.state == "WAITING" { waiting(d) } else if d.over { result(d) } else { match(d) }
            } else if model.searching { searching } else { lobby }
        }
        .task { await model.listen() }
        .task { await model.pollWhileDisconnected() }
        .task(id: challenge) { if let c = challenge { challenge = nil; run { await model.invite(c) } } }
        .confirmationDialog(L("quit_title"), isPresented: $leaving, titleVisibility: .visible) {
            Button(L("forfeit"), role: .destructive) { run { await model.forfeit() } }
            Button(L("stay"), role: .cancel) {}
        } message: { Text(L("forfeit_body")) }
    }

    private func run(_ work: @escaping () async -> Void) { Task { await work() } }

    @ViewBuilder private var lobby: some View {
        Text(L("tab_duels")).font(.display(28)).accessibilityAddTraits(.isHeader)
        if model.searchEnded { Notice(L("no_opponent")) }
        if model.invitation != nil {
            Panel(tone: true) {
                Text(L("invited")).font(.display(22, relativeTo: .title2))
                HStack(spacing: 12) {
                    Button(L("accept")) { run { await model.acceptInvitation() } }.buttonStyle(.primary)
                    Button(L("decline")) { run { await model.declineInvitation() } }.buttonStyle(.secondary)
                }
            }
        }
        Button { run { await model.search("ranked") } } label: {
            ArtPanel("versus", minHeight: 300, slant: Slant(bottomRight: 26), crop: UnitPoint(x: 0.5, y: 0.45)) {
                VStack(alignment: .leading, spacing: 0) { Caption(L("ranked"), font: .display(28)); Caption(L("ranked_help")).padding(.leading, 8) }
                    .padding(EdgeInsets(top: 150, leading: 12, bottom: 16, trailing: 40)).pinned(.bottomLeading)
            }
        }
        .buttonStyle(.plain)
        Button { run { await model.search("casual") } } label: {
            Panel(tone: true, slant: Slant(topLeft: 26), top: 18) { Text(L("casual")).font(.display(22, relativeTo: .title2)); Text(L("casual_help")) }
        }
        .buttonStyle(.plain).rise(18)
        SectionTitle(L("with_friend"))
        Button(L("create_code")) { run { await model.invite() } }.buttonStyle(.secondary)
        HStack(spacing: 12) {
            TextField(L("duel_code"), text: $code).textInputAutocapitalization(.characters).autocorrectionDisabled().modifier(FieldStyle())
                .onChange(of: code) { _, v in code = String(v.uppercased().filter { $0.isLetter || $0.isNumber }.prefix(6)) }
            Button(L("join")) { run { await model.join(code) } }.buttonStyle(.secondary).frame(maxWidth: 140).disabled(code.count != 6)
        }
        SectionTitle(L("history"))
        if model.history?.isEmpty == true { Text(L("no_history")).foregroundStyle(Palette.muted) }
        ForEach(model.history ?? []) { h in
            HStack(spacing: 12) {
                Avatar(h.opponentAvatar, size: 44, lit: h.outcome == "win")
                VStack(alignment: .leading) {
                    Text(h.opponent.isEmpty ? L("deleted_player") : h.opponent).font(.headline)
                    Text(outcome(h.outcome)).foregroundStyle(h.outcome == "win" ? Palette.ink : Palette.muted)
                }
                Spacer()
                VStack(alignment: .trailing) { Text("\(h.score) / \(h.opponentScore)").font(.headline); if let d = h.ratingDelta { Text(signed(d)).foregroundStyle(Palette.muted) } }
            }
            .accessibilityElement(children: .combine)
        }
    }

    private func outcome(_ o: String) -> String { L(["win": "win", "loss": "loss", "draw": "draw"][o] ?? "duel_cancelled") }
    private func signed(_ n: Int) -> String { n > 0 ? "+\(n)" : "\(n)" }

    @ViewBuilder private var searching: some View {
        ArtPanel("duel", minHeight: 380, slant: Slant(bottomRight: 26)) {
            VStack(alignment: .leading, spacing: 0) { Caption(L("searching"), font: .display(28)); Caption(L("searching_help")).padding(.leading, 8) }
                .padding(EdgeInsets(top: 200, leading: 12, bottom: 40, trailing: 12)).pinned(.bottomLeading)
        }
        ProgressView().tint(Palette.ink).frame(maxWidth: .infinity)
        Button(L("cancel")) { run { await model.stopSearch() } }.buttonStyle(.secondary)
    }

    @ViewBuilder private func waiting(_ d: Duel) -> some View {
        Panel(tone: true, padding: 24) {
            Text(L("duel_code")).font(.headline)
            Text(d.inviteCode ?? "").font(.display(40, relativeTo: .largeTitle)).textSelection(.enabled)
            Text(L("waiting_friend"))
        }
        ShareLink(L("share_code"), item: L("share_text", d.inviteCode ?? "")).buttonStyle(.primary)
        Button(L("cancel")) { run { await model.cancelInvite() } }.buttonStyle(.secondary)
    }

    private func name(_ p: DuelPlayer?) -> String { p.flatMap { $0.username.isEmpty ? nil : $0.username } ?? L("opponent") }

    private func card(_ title: String, _ p: DuelPlayer?, open: Bool) -> some View {
        Panel(padding: 12) {
            HStack(spacing: 10) {
                Avatar(p?.avatar ?? "", size: 40)
                VStack(alignment: .leading) { Text(title).font(.headline).lineLimit(1); Text("\(p?.score ?? 0)").font(.display(22, relativeTo: .title2)) }
            }
            Text(open ? L(p?.answered == true ? "has_answered" : "is_thinking") : "\(p?.division ?? ""), \(p?.rating ?? 0)").font(.footnote)
        }
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder private func match(_ d: Duel) -> some View {
        let open = d.state == "IN_PROGRESS"
        if d.state != "READY", let r = d.current {
            HStack(spacing: 12) { card(L("you"), d.me, open: open); card(name(d.opponent), d.opponent, open: open) }
            Text(L("round_of", d.round, d.totalRounds)).font(.headline)
            if open { TimerBar(remaining: r.remainingMs, total: r.timeLimitMs).id("\(d.id)/\(d.round)") }
            Text(r.prompt).font(.title3.bold())
            let mine = r.myChoice ?? model.pending?.choice
            ForEach(r.options) { o in
                let good = !open && o.id == r.solution
                // Le texte porte l'information, la couleur ne fait que l'appuyer.
                let marks = [good ? L("correct") : nil, o.id == mine ? L("you") : nil, !open && o.id == r.opponentChoice ? name(d.opponent) : nil].compactMap { $0 }
                Button { run { await model.answer(o.id) } } label: {
                    Panel(good ? .win : o.id == mine ? (open ? .picked : .quiet) : .plain) {
                        Text(o.label).font(.headline)
                        if !marks.isEmpty { Text(marks.joined(separator: "  ·  ")).font(.footnote) }
                    }
                }
                .buttonStyle(.plain).disabled(!open || mine != nil)
            }
            if !open { Text(r.explanation) }
        } else {
            faceToFace(d)
        }
        Button(L("forfeit")) { leaving = true }.frame(minHeight: 44).sensoryFeedback(trigger: open) { _, now in now ? nil : (d.current?.myPoints ?? 0) > 0 ? .success : .error }
    }

    /// Double page : les deux adversaires face à face pendant le compte à rebours.
    @ViewBuilder private func faceToFace(_ d: Duel) -> some View {
        ArtPanel("versus", minHeight: 500, crop: .top) {
            nameTag(L("you"), d.me, inverse: false).padding(12).pinned(.topLeading, width: 0.66)
            Shout("VS", size: 92, tilt: -9).slam(from: 2.4).accessibilityHidden(true).pinned(.center)
            nameTag(name(d.opponent), d.opponent, inverse: true).padding(12).pinned(.bottomTrailing, width: 0.66)
        }
        .slam(from: 1.08)
        HStack { Text(L("get_ready")).font(.display(28)); Spacer(); Countdown(remaining: d.remainingMs).id("ready\(d.id)") }
    }

    private func nameTag(_ name: String, _ p: DuelPlayer?, inverse: Bool) -> some View {
        VStack(alignment: inverse ? .trailing : .leading, spacing: 0) {
            Caption(name, font: .display(22, relativeTo: .title2), inverse: inverse, oneLine: true)
            if let p { Caption("\(p.division), \(p.rating)", font: .footnote.weight(.medium), inverse: inverse) }
        }
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder private func result(_ d: Duel) -> some View {
        let r = d.result
        let won = r?.outcome == "win", lost = r?.outcome == "loss"
        ArtPanel(won ? "victoire" : lost ? "defaite" : "versus", minHeight: won ? 430 : 320, slant: Slant(bottomRight: 30), crop: UnitPoint(x: 0.5, y: won ? 0.65 : 0.5), framed: false) {
            Shout(outcome(r?.outcome ?? "")).slam(from: 1.9)
                .padding(EdgeInsets(top: 20, leading: 14, bottom: 36, trailing: 14)).pinned(lost ? .bottomLeading : .top)
        }
        .bleed().slam(from: 1.08)
        if let key = reason(r) { Text(L(key)) }
        if d.state == "FINISHED" || d.state == "ABANDONED" {
            HStack(spacing: 12) {
                ForEach([(L("you"), d.me), (name(d.opponent), d.opponent)], id: \.0) { title, p in
                    Panel { Text(title).font(.headline); Text("\(p?.score ?? 0)").font(.display(34, relativeTo: .largeTitle)); Text("\(L("right_answers")) : \(p?.correct ?? 0)/\(d.totalRounds)").font(.footnote) }
                        .accessibilityElement(children: .combine)
                }
            }
            if let delta = r?.ratingDelta, let before = r?.ratingBefore { Text(L("rating_change", before + delta, signed(delta))).font(.title3.bold()) }
            if let xp = r?.xp, xp > 0 { Text(L("xp_gained", xp)).font(.display(22, relativeTo: .title2)) }
            Button(L("rematch")) { run { await model.rematch() } }.buttonStyle(.primary).disabled(model.busy)
        }
        Button(L("close")) { model.leave() }.buttonStyle(.secondary)
    }

    private func reason(_ r: DuelResult?) -> String? {
        switch r?.reason {
        case "opponent_left", "forfeit": r?.outcome == "win" ? "reason_left" : "reason_you_left"
        case "both_inactive": "reason_idle"
        case "server_interruption": "reason_outage"
        case "invitation_expired": "reason_expired"
        case "declined", "replaced", "cancelled_by_creator": "reason_declined"
        default: nil
        }
    }
}
