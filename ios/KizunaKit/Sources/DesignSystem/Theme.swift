import Core
import CoreText
import SwiftUI

/// Texte traduit. Les clés sont communes aux deux applications.
public func L(_ key: String, _ args: CVarArg...) -> String {
    let format = NSLocalizedString(key, bundle: .module, comment: "")
    return args.isEmpty ? format : String(format: format, locale: .current, arguments: args)
}

private extension Color {
    init(light: UInt32, dark: UInt32) {
        self.init(uiColor: UIColor { t in
            let v = t.userInterfaceStyle == .dark ? dark : light
            return UIColor(red: CGFloat(v >> 16 & 0xFF) / 255, green: CGFloat(v >> 8 & 0xFF) / 255, blue: CGFloat(v & 0xFF) / 255, alpha: 1)
        })
    }
}

/// Une planche de manga : encre noire, papier blanc, gris de trame. La couleur est une récompense,
/// elle n'apparaît que sur une bonne réponse, une victoire ou un succès débloqué.
/// La nuit, la page devient noire et les dessins gardent leur papier.
public struct Stock: Sendable {
    public let paper, ink: Color
    public static let plain = Stock(paper: Palette.panel, ink: Palette.ink)
    /// Gris de trame, pour les messages et les choix appariés.
    public static let quiet = Stock(paper: Color(light: 0xE7E6EA, dark: 0x2B2932), ink: Palette.ink)
    /// Négatif : l'élément choisi.
    public static let picked = Stock(paper: Palette.ink, ink: Palette.paper)
    /// Jaune soleil : ce qui est juste ou gagné.
    public static let win = Stock(paper: Color(light: 0xFFC914, dark: 0xFFC914), ink: Palette.black)
}

public enum Palette {
    /// Encre des dessins et des cartouches, identique le jour et la nuit.
    public static let black = Color(light: 0x0B0A0D, dark: 0x0B0A0D)
    public static let ink = Color(light: 0x0B0A0D, dark: 0xF5F4F7)
    public static let paper = Color(light: 0xFFFFFF, dark: 0x0B0A0D)
    public static let panel = Color(light: 0xFFFFFF, dark: 0x17161B)
    public static let muted = Color(light: 0x5B5A63, dark: 0xADABB6)
    public static let line = Color(light: 0xC6C5CC, dark: 0x46444F)
    /// Rouge corail : temps presque écoulé, série de bonnes réponses.
    public static let spot = Color(light: 0xCF1238, dark: 0xFF7088)
    public static let wrong = Color(light: 0xB5102F, dark: 0xFF8E9E)
}

public extension Font {
    private static let registered: Bool = {
        guard let url = Bundle.module.url(forResource: "DelaGothicOne", withExtension: "ttf") else { return false }
        return CTFontManagerRegisterFontsForURL(url as CFURL, .process, nil)
    }()
    /// Police d'affichage, qui suit la taille de texte choisie par la personne.
    static func display(_ size: CGFloat, relativeTo style: TextStyle = .title) -> Font {
        registered ? .custom("DelaGothicOne-Regular", size: size, relativeTo: style) : .system(style, weight: .black)
    }
}

/// Traduit un échec. Un code inconnu reste un message clair, jamais une erreur brute.
public func errorText(_ error: Error) -> String {
    guard let e = error as? APIError else { return L(error is NetworkError ? "err_network" : "err_server") }
    let keys = [
        "invalid_credentials": "err_credentials", "email_taken": "err_email_taken", "username_taken": "err_username_taken", "invalid_code": "err_code",
        "invite_not_found": "err_invite", "rate_limited": "err_rate", "account_suspended": "err_suspended", "email_not_verified": "err_verify",
        "already_in_duel": "err_in_duel", "duel_unavailable": "err_duel_gone", "rematch_expired": "err_duel_gone", "own_duel": "err_own_duel",
        "challenge_already_played": "err_played", "not_enough_questions": "err_questions", "wrong_password": "err_password", "not_found": "err_not_found",
        "validation_failed": "err_validation",
    ]
    return L(keys[e.code] ?? "err_server")
}
