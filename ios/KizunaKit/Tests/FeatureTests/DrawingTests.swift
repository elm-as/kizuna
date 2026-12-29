@testable import DesignSystem
import XCTest

/// Un dessin absent ou illisible laisserait une case blanche sans rien signaler.
final class DrawingTests: XCTestCase {
    func testEveryDrawingLoads() {
        let scenes = ["defi", "duel", "rapide", "regard", "juste", "faux", "versus", "victoire", "defaite", "couverture", "son_don", "son_gan"]
        let icons = ["icone_accueil", "icone_duels", "icone_classement", "icone_profil"]
        for name in scenes + icons + avatars.map({ "masque_" + $0 }) {
            XCTAssertGreaterThan(Drawing.image(name)?.size.width ?? 0, 0, name)
        }
    }

    func testAFrameStaysInsideItsPanel() {
        let corners = Slant(topRight: 10, bottomRight: 26).corners(CGRect(x: 0, y: 0, width: 200, height: 100), inset: 2)
        XCTAssertEqual(corners.map(\.y), [2, 12, 72, 98])
        XCTAssertEqual(corners.map(\.x), [2, 198, 198, 2])
    }
}
