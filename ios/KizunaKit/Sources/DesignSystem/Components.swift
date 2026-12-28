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

/// Case : filet d'encre, papier uni, trame facultative.
public struct Panel<Content: View>: View {
    let stock: Stock, tone: Bool, padding: CGFloat, content: Content
    public init(_ stock: Stock = .plain, tone: Bool = false, padding: CGFloat = 16, @ViewBuilder content: () -> Content) {
        self.stock = stock; self.tone = tone; self.padding = padding; self.content = content()
    }
    public var body: some View {
        VStack(alignment: .leading, spacing: 4) { content }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(padding)
            .foregroundStyle(stock.ink)
            .background { ZStack { stock.paper; if tone { Screentone(color: stock.ink.opacity(0.16)) } } }
            .overlay(Rectangle().strokeBorder(stock.ink, lineWidth: 2))
            .contentShape(Rectangle())
    }
}

public struct InkButtonStyle: ButtonStyle {
    let primary: Bool
    @Environment(\.isEnabled) private var enabled
    public init(primary: Bool) { self.primary = primary }
    public func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.body.weight(.bold))
            .multilineTextAlignment(.center)
            .padding(.horizontal, 20).padding(.vertical, 14)
            .frame(maxWidth: .infinity, minHeight: 52)
            .foregroundStyle(!enabled ? Palette.muted : primary ? Palette.onSpot : Palette.ink)
            .background(primary ? (enabled ? Palette.spot : Palette.line) : Color.clear)
            .overlay(Rectangle().strokeBorder(primary ? Color.clear : enabled ? Palette.ink : Palette.line, lineWidth: 2))
            .opacity(configuration.isPressed ? 0.75 : 1)
            .contentShape(Rectangle())
    }
}
public extension ButtonStyle where Self == InkButtonStyle {
    static var primary: InkButtonStyle { InkButtonStyle(primary: true) }
    static var secondary: InkButtonStyle { InkButtonStyle(primary: false) }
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
    public init(_ text: String, _ stock: Stock = .yellow) { self.text = text; self.stock = stock }
    public var body: some View {
        Text(text).font(.subheadline).foregroundStyle(stock.ink).padding(12).frame(maxWidth: .infinity, alignment: .leading).background(stock.paper)
            .onAppear { AccessibilityNotification.Announcement(text).post() }
    }
}

public struct Meter: View {
    let fraction: Double, color: Color
    public init(_ fraction: Double, color: Color = Palette.spot) { self.fraction = min(max(fraction, 0), 1); self.color = color }
    public var body: some View {
        GeometryReader { g in
            ZStack(alignment: .leading) { Palette.panel; color.frame(width: g.size.width * fraction) }
        }
        .frame(height: 10).overlay(Rectangle().strokeBorder(Palette.ink, lineWidth: 1.5)).accessibilityHidden(true)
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

/// Masques dessinés en code : aucun fichier image, donc aucun droit d'auteur à gérer.
public struct Avatar: View {
    let index: Int, size: CGFloat
    public init(_ key: String, size: CGFloat) { index = avatars.firstIndex(of: key) ?? 0; self.size = size }

    private static let masks: [[CGFloat]] = [
        [6, 12, 18, 12, 16, 21, 12, 23, 8, 21], [3, 2, 9, 8, 15, 8, 21, 2, 20, 14, 12, 23, 4, 14],
        [5, 8, 4, 1, 9, 6, 15, 6, 20, 1, 19, 8, 20, 17, 15, 22, 9, 22, 4, 17], [5, 4, 19, 4, 20, 15, 12, 23, 4, 15],
        [4, 3, 9, 7, 15, 7, 20, 3, 21, 15, 16, 21, 8, 21, 3, 15], [8, 7, 3, 1, 10, 4, 14, 4, 21, 1, 16, 7, 20, 12, 15, 22, 9, 22, 4, 12],
        [4, 9, 8, 3, 16, 3, 20, 9, 17, 15, 12, 23, 7, 15], [4, 4, 8, 5, 16, 5, 20, 4, 21, 14, 15, 21, 9, 21, 3, 14],
    ]
    private static let eyes: [CGFloat] = [13.5, 11, 10, 9, 11.5, 10, 8, 11]
    private static let marks: [[[CGFloat]]] = [
        [], [[11, 20, 13, 20, 12, 22]], [[8, 17, 10, 17, 9, 21], [14, 17, 16, 17, 15, 21]], [[11, 11, 13, 11, 14, 21, 10, 21]],
        [[11, 16, 13, 16, 12, 17.5]], [[10, 19, 14, 19, 12, 20.5]], [[9.5, 14, 14.5, 14, 12, 22]], [[5, 10, 11, 10, 9, 15], [19, 10, 13, 10, 15, 15]],
    ]

    public var body: some View {
        let stock = [Stock.sky, .yellow, .pink, .mint][index % 4]
        Canvas { ctx, area in
            let u = min(area.width, area.height) / 24
            func poly(_ p: [CGFloat], _ color: Color) {
                var path = Path()
                path.move(to: CGPoint(x: p[0] * u, y: p[1] * u))
                for k in stride(from: 2, to: p.count, by: 2) { path.addLine(to: CGPoint(x: p[k] * u, y: p[k + 1] * u)) }
                path.closeSubpath()
                ctx.fill(path, with: .color(color))
            }
            if index == 0 { poly([1, 11, 12, 3, 23, 11], stock.ink) }
            poly(Self.masks[index], stock.ink)
            let y = Self.eyes[index]
            if index == 7 { Self.marks[7].forEach { poly($0, Palette.spot) } }
            poly([7, y, 11, y + 1.6, 7.6, y + 2.6], stock.paper)
            poly([17, y, 13, y + 1.6, 16.4, y + 2.6], stock.paper)
            if index != 7 { Self.marks[index].forEach { poly($0, index == 2 ? stock.paper : Palette.spot) } }
        }
        .frame(width: size, height: size).background(stock.paper).overlay(Rectangle().strokeBorder(stock.ink, lineWidth: 2)).accessibilityHidden(true)
    }
}

public struct FieldStyle: ViewModifier {
    public init() {}
    public func body(content: Content) -> some View {
        content.padding(14).frame(minHeight: 52).background(Palette.panel).overlay(Rectangle().strokeBorder(Palette.ink, lineWidth: 2))
    }
}
