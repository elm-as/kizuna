import SwiftUI

/// Trame de points, comme sur une planche : la densité augmente vers le coin inférieur droit.
private struct Screentone: View {
    let color: Color
    var body: some View {
        Canvas { ctx, size in
            let step: CGFloat = 9
            var row = 0
            var y: CGFloat = 0
            while y < size.height + step {
                var x: CGFloat = row % 2 == 0 ? 0 : step / 2
                while x < size.width + step {
                    let t = (x / size.width + y / size.height) / 2
                    let r = step * 0.42 * min(max((t - 0.45) / 0.55, 0), 1)
                    if r > 0.2 { ctx.fill(Path(ellipseIn: CGRect(x: x - r, y: y - r, width: 2 * r, height: 2 * r)), with: .color(color)) }
                    x += step
                }
                y += step / 2
                row += 1
            }
        }
        .accessibilityHidden(true)
        .allowsHitTesting(false)
    }
}

/// Case : filet d'encre tracé à la main, papier uni, trame facultative.
public struct Panel<Content: View>: View {
    let stock: Stock, tone: Bool, slant: Slant, padding: CGFloat, top: CGFloat, content: Content
    /// `top` : espace ajouté en haut, sous un bord penché.
    public init(_ stock: Stock = .plain, tone: Bool = false, slant: Slant = Slant(), padding: CGFloat = 16, top: CGFloat = 0, @ViewBuilder content: () -> Content) {
        self.stock = stock; self.tone = tone; self.slant = slant; self.padding = padding; self.top = top; self.content = content()
    }
    public var body: some View {
        VStack(alignment: .leading, spacing: 4) { content }
            .multilineTextAlignment(.leading)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(padding).padding(.top, top)
            .foregroundStyle(stock.ink)
            .background { ZStack { stock.paper; if tone { Screentone(color: stock.ink.opacity(0.16)) } }.clipShape(slant) }
            .inkFrame(Palette.ink, slant)
            .contentShape(slant)
    }
}

public struct InkButtonStyle: ButtonStyle {
    public enum Kind { case primary, secondary, onArt }
    let kind: Kind
    @Environment(\.isEnabled) private var enabled
    public init(_ kind: Kind) { self.kind = kind }

    private var ink: Color {
        switch kind {
        case .onArt: .white
        case .primary: enabled ? Palette.paper : Palette.muted
        case .secondary: enabled ? Palette.ink : Palette.muted
        }
    }
    private var paper: Color {
        switch kind {
        case .onArt: Palette.black
        case .primary: enabled ? Palette.ink : Stock.quiet.paper
        case .secondary: Palette.panel
        }
    }
    private var frame: Color {
        switch kind {
        case .onArt: .white
        case .primary: .clear
        case .secondary: enabled ? Palette.ink : Palette.line
        }
    }

    public func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.body.weight(.bold))
            .multilineTextAlignment(.center)
            .padding(.horizontal, 20).padding(.vertical, 14)
            .frame(maxWidth: .infinity, minHeight: 52)
            .foregroundStyle(ink)
            .background(paper, in: RoundedRectangle(cornerRadius: kind == .primary ? 3 : 0))
            .inkFrame(frame, width: kind == .onArt ? 3 : 2.5)
            .opacity(configuration.isPressed ? 0.75 : 1)
            .contentShape(Rectangle())
    }
}
/// Case à toucher. Contrairement au style `.plain`, elle ne pâlit pas une fois désactivée : la réponse donnée doit rester lisible.
public struct PanelButtonStyle: ButtonStyle {
    public init() {}
    public func makeBody(configuration: Configuration) -> some View { configuration.label.opacity(configuration.isPressed ? 0.75 : 1) }
}
public extension ButtonStyle where Self == PanelButtonStyle {
    static var panel: PanelButtonStyle { PanelButtonStyle() }
}

public extension ButtonStyle where Self == InkButtonStyle {
    static var primary: InkButtonStyle { InkButtonStyle(.primary) }
    static var secondary: InkButtonStyle { InkButtonStyle(.secondary) }
    /// Posé sur un dessin : noir cerné de blanc, de jour comme de nuit.
    static var onArt: InkButtonStyle { InkButtonStyle(.onArt) }
}

/// Colonne défilante centrée : le même écran reste lisible de l'iPhone à l'iPad.
public struct Page<Content: View>: View {
    let maxWidth: CGFloat, content: Content
    public init(maxWidth: CGFloat = 640, @ViewBuilder content: () -> Content) { self.maxWidth = maxWidth; self.content = content() }
    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) { content }
                .frame(maxWidth: maxWidth, alignment: .leading)
                .padding(20)
                .frame(maxWidth: .infinity)
        }
        .background(Palette.paper.ignoresSafeArea())
        .foregroundStyle(Palette.ink)
        .scrollDismissesKeyboard(.interactively)
    }
}

public struct SectionTitle: View {
    let text: String
    public init(_ text: String) { self.text = text }
    public var body: some View { Text(text).font(.title3.bold()).accessibilityAddTraits(.isHeader).padding(.top, 8) }
}

public struct LoadingView: View {
    public init() {}
    public var body: some View { ProgressView(L("loading")).frame(maxWidth: .infinity, minHeight: 240).frame(maxHeight: .infinity).background(Palette.paper) }
}

public struct ErrorView: View {
    let error: Error, retry: () -> Void
    public init(_ error: Error, retry: @escaping () -> Void) { self.error = error; self.retry = retry }
    public var body: some View {
        VStack(spacing: 16) {
            Text(errorText(error)).multilineTextAlignment(.center)
            Button(L("retry"), action: retry).buttonStyle(.primary)
        }
        .frame(maxWidth: 420).padding(24).frame(maxWidth: .infinity, maxHeight: .infinity).background(Palette.paper)
    }
}

public struct Notice: View {
    let text: String, stock: Stock
    public init(_ text: String, _ stock: Stock = .quiet) { self.text = text; self.stock = stock }
    public var body: some View {
        Text(text).font(.subheadline).foregroundStyle(stock.ink).padding(12).frame(maxWidth: .infinity, alignment: .leading).background(stock.paper).inkFrame(stock.ink)
            .onAppear { AccessibilityNotification.Announcement(text).post() }
    }
}

public struct Meter: View {
    let fraction: Double, color: Color
    public init(_ fraction: Double, color: Color = Palette.ink) { self.fraction = min(max(fraction, 0), 1); self.color = color }
    public var body: some View {
        ZStack { Palette.panel; Filling(fraction: fraction).fill(color) }
            .frame(height: 13).inkFrame().accessibilityHidden(true)
    }
}

/// Remplissage au bout penché, comme un trait de vitesse.
private struct Filling: Shape {
    let fraction: Double
    func path(in r: CGRect) -> Path {
        let end = r.width * CGFloat(fraction)
        guard end > 0 else { return Path() }
        var p = Path()
        p.addLines([r.origin, CGPoint(x: r.minX + end, y: r.minY), CGPoint(x: r.minX + (fraction >= 1 ? end : max(end - r.height * 0.7, 0)), y: r.maxY), CGPoint(x: r.minX, y: r.maxY)])
        p.closeSubpath()
        return p
    }
}

/// Grand décompte en secondes, pour l'entrée en duel.
public struct Countdown: View {
    @State private var end: ContinuousClock.Instant
    public init(remaining: Int) { _end = State(initialValue: ContinuousClock.now + .milliseconds(remaining)) }
    public var body: some View {
        TimelineView(.periodic(from: .now, by: 0.1)) { _ in
            let left = max(0, ContinuousClock.now.duration(to: end) / Duration.seconds(1))
            Text("\(Int(left.rounded(.up)))").font(.display(56, relativeTo: .largeTitle))
        }
    }
}

/// Décompte. La durée vient du serveur, l'horloge est monotone : changer l'heure du téléphone est sans effet.
public struct TimerBar: View {
    let remaining: Int, total: Int, onEnd: () -> Void
    @State private var end: ContinuousClock.Instant
    /// Donner un `.id` différent à chaque question pour repartir de zéro.
    public init(remaining: Int, total: Int, onEnd: @escaping () -> Void = {}) {
        self.remaining = remaining; self.total = total; self.onEnd = onEnd
        _end = State(initialValue: ContinuousClock.now + .milliseconds(remaining))
    }
    public var body: some View {
        TimelineView(.periodic(from: .now, by: 0.1)) { _ in
            let left = max(0, ContinuousClock.now.duration(to: end) / Duration.milliseconds(1))
            let seconds = Int((left / 1000).rounded(.up))
            HStack(spacing: 12) {
                Meter(left / Double(max(total, 1)), color: left < 5000 ? Palette.spot : Palette.ink)
                Text("\(seconds)").font(.body.bold().monospacedDigit()).foregroundStyle(left < 5000 ? Palette.spot : Palette.ink).frame(minWidth: 28, alignment: .trailing)
            }
            .accessibilityElement().accessibilityLabel(L("seconds_left", seconds))
        }
        .task {
            try? await Task.sleep(until: end, clock: .continuous)
            if !Task.isCancelled { onEnd() }
        }
    }
}

public struct Stat: View {
    let label: String, value: String
    public init(_ label: String, _ value: String) { self.label = label; self.value = value }
    public var body: some View {
        VStack(alignment: .leading) { Text(value).font(.display(22, relativeTo: .title2)); Text(label).font(.footnote) }
            .frame(maxWidth: .infinity, alignment: .leading).accessibilityElement(children: .combine)
    }
}

public let avatars = ["ronin", "kitsune", "oni", "tengu", "neko", "ryu", "karasu", "tanuki"]

/// Masques originaux, dessinés par scripts/dessins. `lit` met en couleur : soi-même, ou un vainqueur.
public struct Avatar: View {
    let key: String, size: CGFloat, lit: Bool
    public init(_ key: String, size: CGFloat, lit: Bool = false) { self.key = avatars.contains(key) ? key : avatars[0]; self.size = size; self.lit = lit }
    public var body: some View {
        ZStack {
            lit ? Stock.win.paper : Color(red: 0.867, green: 0.863, blue: 0.886)
            if let mask = Drawing.image("masque_" + key) { Image(uiImage: mask).resizable().scaledToFit() }
        }
        .frame(width: size, height: size).inkFrame(width: 2).accessibilityHidden(true)
    }
}

public struct FieldStyle: ViewModifier {
    public init() {}
    public func body(content: Content) -> some View {
        content.padding(14).frame(minHeight: 52).background(Palette.panel).inkFrame()
    }
}
