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

/// Une encre indigo et une feuille de couleur par activité, comme les magazines de prépublication.
/// La nuit, l'encre devient le fond et le papier la lumière.
public struct Stock: Sendable {
    public let paper, ink: Color
    public static let pink = Stock(paper: Color(light: 0xFFC9D2, dark: 0x4A1E3A), ink: Color(light: 0x1B1F4B, dark: 0xFFC9D2))
    public static let mint = Stock(paper: Color(light: 0xBFE6CF, dark: 0x16404A), ink: Color(light: 0x1B1F4B, dark: 0xBFE6CF))
    public static let sky = Stock(paper: Color(light: 0xBFD9F5, dark: 0x1F3A70), ink: Color(light: 0x1B1F4B, dark: 0xBFD9F5))
    public static let yellow = Stock(paper: Color(light: 0xFFE27A, dark: 0x4A3F1E), ink: Color(light: 0x1B1F4B, dark: 0xFFE27A))
    public static let plain = Stock(paper: Palette.panel, ink: Palette.ink)
    public static let picked = Stock(paper: Palette.ink, ink: Palette.paper)
}

public enum Palette {
    public static let ink = Color(light: 0x1B1F4B, dark: 0xE8EBF7)
    public static let paper = Color(light: 0xE9ECEE, dark: 0x0F1130)
    public static let panel = Color(light: 0xFAFBFB, dark: 0x181B42)
    public static let muted = Color(light: 0x555B80, dark: 0xA4AAD0)
    public static let line = Color(light: 0xC3C9D6, dark: 0x343A70)
    public static let spot = Color(light: 0xD1123F, dark: 0xFF6F8B)
    public static let onSpot = Color(light: 0xFFFFFF, dark: 0x2B0510)
    public static let right = Color(light: 0x0D6B4F, dark: 0x7FD9B4)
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
