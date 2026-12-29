import SwiftUI

/// Case dont les bords du haut et du bas peuvent être penchés : chaque valeur est un retrait vers l'intérieur.
public struct Slant: Shape {
    let topLeft, topRight, bottomRight, bottomLeft: CGFloat
    public init(topLeft: CGFloat = 0, topRight: CGFloat = 0, bottomRight: CGFloat = 0, bottomLeft: CGFloat = 0) {
        self.topLeft = topLeft; self.topRight = topRight; self.bottomRight = bottomRight; self.bottomLeft = bottomLeft
    }
    func corners(_ r: CGRect, inset i: CGFloat = 0) -> [CGPoint] {
        [CGPoint(x: r.minX + i, y: r.minY + topLeft + i), CGPoint(x: r.maxX - i, y: r.minY + topRight + i),
         CGPoint(x: r.maxX - i, y: r.maxY - bottomRight - i), CGPoint(x: r.minX + i, y: r.maxY - bottomLeft - i)]
    }
    public func path(in rect: CGRect) -> Path {
        var p = Path()
        p.addLines(corners(rect))
        p.closeSubpath()
        return p
    }
}

/// Bord tracé à la règle et à la plume : l'épaisseur varie, comme de l'encre sur du papier.
private struct InkFrame: Shape {
    let slant: Slant, width: CGFloat

    func path(in rect: CGRect) -> Path {
        let p = slant.corners(rect, inset: width * 0.55)
        var frame = Path()
        for k in 0..<4 { trace(&frame, from: p[k], to: p[(k + 1) % 4], seed: Double(rect.width) * 0.03 + Double(k) * 1.7) }
        return frame
    }

    private func trace(_ path: inout Path, from a: CGPoint, to b: CGPoint, seed: Double) {
        let length = max(hypot(b.x - a.x, b.y - a.y), 1)
        let nx = -(b.y - a.y) / length, ny = (b.x - a.x) / length
        let steps = min(max(Int(length / 7), 4), 160)
        func point(_ i: Int, side: CGFloat, phase: Double) -> CGPoint {
            let t = CGFloat(i) / CGFloat(steps)
            let d = Double(length * t)
            let wave: Double = 1 + 0.20 * sin(d * 0.071 + phase) + 0.13 * sin(d * 0.23 + phase * 2.3)
            let half = width / 2 * CGFloat(wave) * side
            return CGPoint(x: a.x + (b.x - a.x) * t + nx * half, y: a.y + (b.y - a.y) * t + ny * half)
        }
        var outline: [CGPoint] = []
        for i in 0...steps { outline.append(point(i, side: 1, phase: seed)) }
        for i in (0...steps).reversed() { outline.append(point(i, side: -1, phase: seed + 4)) }
        path.addLines(outline)
        path.closeSubpath()
    }
}

/// Dessins originaux tracés par scripts/dessins : aucun droit d'auteur à gérer.
enum Drawing {
    private static let cache = NSCache<NSString, UIImage>()
    static func image(_ name: String) -> UIImage? {
        if let known = cache.object(forKey: name as NSString) { return known }
        guard let url = Bundle.module.url(forResource: name, withExtension: "webp"), let raw = UIImage(contentsOfFile: url.path) else { return nil }
        let ready = raw.preparingForDisplay() ?? raw
        cache.setObject(ready, forKey: name as NSString)
        return ready
    }
}

/// Icône d'onglet au pinceau ; la barre d'iOS la teinte.
public func tabIcon(_ name: String) -> Image {
    guard let source = Drawing.image(name) else { return Image(systemName: "circle") }
    let size = CGSize(width: 27, height: 27)
    let small = UIGraphicsImageRenderer(size: size).image { _ in source.draw(in: CGRect(origin: .zero, size: size)) }
    return Image(uiImage: small.withRenderingMode(.alwaysTemplate))
}

/// Dessin qui remplit sa case ; `crop` choisit la partie gardée.
private struct Art: View {
    let name: String, crop: UnitPoint
    var body: some View {
        GeometryReader { g in
            if let image = Drawing.image(name) {
                let scale = max(g.size.width / image.size.width, g.size.height / image.size.height)
                let w = image.size.width * scale, h = image.size.height * scale
                Image(uiImage: image).resizable().frame(width: w, height: h)
                    .offset(x: (g.size.width - w) * crop.x, y: (g.size.height - h) * crop.y)
            }
        }
        .background(Color.white)
        // Le dessin déborde de sa case : sans cela, il prendrait les touchers de la case voisine.
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }
}

/// Onomatopée dessinée, posée sur un dessin.
public struct Sound: View {
    let name: String, height: CGFloat
    public init(_ name: String, height: CGFloat) { self.name = name; self.height = height }
    public var body: some View {
        if let image = Drawing.image(name) {
            Image(uiImage: image).resizable().scaledToFit().frame(height: height).allowsHitTesting(false).accessibilityHidden(true)
        }
    }
}

private struct Pin: LayoutValueKey {
    struct Value { var to = UnitPoint.topLeading, width: CGFloat = 1 }
    static let defaultValue = Value()
}
public extension View {
    /// Place de l'élément dans une case illustrée, et part de la largeur qu'il peut occuper. À écrire en dernier.
    func pinned(_ to: UnitPoint, width: CGFloat = 1) -> some View { layoutValue(key: Pin.self, value: Pin.Value(to: to, width: width)) }
}

/// Pose chaque élément à sa place. La case grandit avec le texte, jamais l'inverse.
private struct Poster: Layout {
    let minHeight: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let width = proposal.width ?? 320
        let tallest = subviews.map { $0.sizeThatFits(room($0, width)).height }.max() ?? 0
        let offered = proposal.height ?? 0
        return CGSize(width: width, height: max(minHeight, tallest, offered.isFinite ? offered : 0))
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        for view in subviews {
            let to = view[Pin.self].to
            view.place(at: CGPoint(x: bounds.minX + bounds.width * to.x, y: bounds.minY + bounds.height * to.y), anchor: to, proposal: room(view, bounds.width))
        }
    }

    private func room(_ view: LayoutSubview, _ width: CGFloat) -> ProposedViewSize { ProposedViewSize(width: width * view[Pin.self].width, height: nil) }
}

/// Case illustrée. Le dessin est décoratif : tout ce qu'il faut savoir est écrit dans `content`.
public struct ArtPanel<Content: View>: View {
    let art: String, minHeight: CGFloat, slant: Slant, crop: UnitPoint, framed: Bool, content: Content
    @Environment(\.colorScheme) private var scheme

    public init(_ art: String, minHeight: CGFloat, slant: Slant = Slant(), crop: UnitPoint = .center, framed: Bool = true, @ViewBuilder content: () -> Content) {
        self.art = art; self.minHeight = minHeight; self.slant = slant; self.crop = crop; self.framed = framed; self.content = content()
    }

    public var body: some View {
        Poster(minHeight: minHeight) { content }
            .foregroundStyle(Palette.black)
            .background { Art(name: art, crop: crop) }
            .clipShape(slant)
            .inkFrame(framed ? (scheme == .dark ? Palette.ink : Palette.black) : .clear, slant, width: 3)
            .contentShape(slant)
    }
}
public extension ArtPanel where Content == EmptyView {
    init(_ art: String, minHeight: CGFloat, slant: Slant = Slant(), crop: UnitPoint = .center) {
        self.init(art, minHeight: minHeight, slant: slant, crop: crop) { EmptyView() }
    }
}

/// Cartouche : le cadre blanc où le manga pose son texte. Il garde les couleurs du papier, même la nuit.
public struct Caption: View {
    let text: String, font: Font, inverse: Bool, oneLine: Bool
    public init(_ text: String, font: Font = .subheadline, inverse: Bool = false, oneLine: Bool = false) {
        self.text = text; self.font = font; self.inverse = inverse; self.oneLine = oneLine
    }
    public var body: some View {
        Text(text).font(font).multilineTextAlignment(.leading)
            .lineLimit(oneLine ? 1 : nil).minimumScaleFactor(oneLine ? 0.5 : 1)
            .padding(.horizontal, 12).padding(.vertical, 7)
            .foregroundStyle(inverse ? Color.white : Palette.black)
            .background(inverse ? Palette.black : Color.white)
            .inkFrame(inverse ? Color.white : Palette.black)
    }
}

/// Titre crié : lettres blanches cernées d'encre, posées de travers.
public struct Shout: View {
    let text: String, size: CGFloat, tilt: Double
    @ScaledMetric private var edge: CGFloat

    public init(_ text: String, size: CGFloat = 56, tilt: Double = -4) {
        self.text = text; self.size = size; self.tilt = tilt
        _edge = ScaledMetric(wrappedValue: size * 0.11, relativeTo: .largeTitle)
    }

    public var body: some View {
        ZStack {
            // SwiftUI ne sait pas cerner un texte : le contour est fait de copies décalées en cercle.
            ForEach(0..<20, id: \.self) { k in
                let angle = Double(k) / 20 * 2 * Double.pi
                line(Palette.black).offset(x: CGFloat(cos(angle)) * edge, y: CGFloat(sin(angle)) * edge)
            }
            line(Color.white)
        }
        .padding(edge)
        // Une seule image, tournée ensuite : tournées une à une, les copies superposées donnent un bord en escalier.
        .drawingGroup()
        .rotationEffect(.degrees(tilt))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(text)
    }

    private func line(_ color: Color) -> some View {
        Text(text).font(.display(size, relativeTo: .largeTitle)).foregroundStyle(color).lineLimit(1).minimumScaleFactor(0.4)
    }
}

/// Un ovale irrégulier dont la pointe monte vers le personnage.
private struct BubbleShape: Shape {
    static let tail: CGFloat = 24
    func path(in r: CGRect) -> Path {
        let edge: CGFloat = 3, tail = Self.tail
        let cx = r.midX, cy = r.minY + tail + (r.height - tail) / 2
        let rx = r.width / 2 - edge, ry = (r.height - tail) / 2 - edge
        func soft(_ v: Double) -> CGFloat { CGFloat(pow(abs(v), 0.55) * (v < 0 ? -1 : 1)) }
        // Ovale presque rectangulaire, légèrement bosselé, parcouru depuis la pointe.
        var points: [CGPoint] = []
        for k in 0...72 {
            let angle: Double = -1.09 + Double(k) / 72 * (2 * Double.pi - 0.12)
            let bump = CGFloat(1 - 0.012 * (1 + sin(Double(k) * 0.52)))
            points.append(CGPoint(x: cx + rx * soft(cos(angle)) * bump, y: cy + ry * soft(sin(angle)) * bump))
        }
        let to = points[0], from = points[72]
        var p = Path()
        p.move(to: to)
        for k in 1..<72 {
            let middle = CGPoint(x: (points[k].x + points[k + 1].x) / 2, y: (points[k].y + points[k + 1].y) / 2)
            p.addQuadCurve(to: middle, control: points[k])
        }
        p.addLine(to: from)
        let tip = CGPoint(x: from.x + 10, y: r.minY + edge)
        p.addQuadCurve(to: tip, control: CGPoint(x: from.x + 6, y: from.y - tail * 0.45))
        p.addQuadCurve(to: to, control: CGPoint(x: tip.x - 1, y: to.y - tail * 0.3))
        p.closeSubpath()
        return p
    }
}

/// Bulle de dialogue : la question est dite par le personnage au-dessus.
public struct Bubble<Content: View>: View {
    let content: Content
    public init(@ViewBuilder content: () -> Content) { self.content = content() }
    public var body: some View {
        content
            .padding(EdgeInsets(top: 38, leading: 26, bottom: 18, trailing: 26))
            .frame(maxWidth: .infinity)
            .background {
                ZStack {
                    BubbleShape().fill(Palette.panel)
                    BubbleShape().stroke(Palette.ink, style: StrokeStyle(lineWidth: 3, lineJoin: .round))
                }
            }
    }
}

/// Arrivée « coup de poing » : l'élément tombe sur la page. Sans effet si la personne réduit les animations.
private struct Slam: ViewModifier {
    let from: CGFloat
    @Environment(\.accessibilityReduceMotion) private var reduced
    @State private var landed = false
    func body(content: Content) -> some View {
        content
            .scaleEffect(landed || reduced ? 1 : from)
            .opacity(landed || reduced ? 1 : 0)
            .onAppear { withAnimation(reduced ? nil : .spring(response: 0.34, dampingFraction: 0.55)) { landed = true } }
    }
}

public extension View {
    func inkFrame(_ color: Color = Palette.ink, _ slant: Slant = Slant(), width: CGFloat = 2.5) -> some View {
        overlay { InkFrame(slant: slant, width: width).fill(color).allowsHitTesting(false).accessibilityHidden(true) }
    }
    func slam(from: CGFloat = 1.35) -> some View { modifier(Slam(from: from)) }
    /// Fait déborder un élément des marges de la page, jusqu'au bord.
    func bleed(_ side: CGFloat = 20) -> some View { padding(.horizontal, -side) }
    /// Remonte un élément sous le bord penché de celui qui le précède.
    func rise(_ by: CGFloat) -> some View { padding(.top, -by) }
}
