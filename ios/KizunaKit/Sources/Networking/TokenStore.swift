import Core
import Foundation
import Security

public protocol TokenStore: Sendable {
    func read() -> Tokens?
    func write(_ tokens: Tokens?)
}

/// Jetons dans le trousseau, liés à cet appareil : ils ne partent ni dans une sauvegarde ni sur iCloud.
public final class KeychainTokenStore: TokenStore, @unchecked Sendable {
    private let service = "app.kizuna.tokens"
    private let lock = NSLock()

    public init(defaults: UserDefaults = .standard) {
        // Le trousseau survit à une désinstallation : on repart de zéro à la première ouverture.
        if !defaults.bool(forKey: "installed") { write(nil); defaults.set(true, forKey: "installed") }
    }

    private var query: [CFString: Any] { [kSecClass: kSecClassGenericPassword, kSecAttrService: service, kSecAttrAccount: "session"] }

    public func read() -> Tokens? {
        lock.lock(); defer { lock.unlock() }
        var q = query
        q[kSecReturnData] = true
        q[kSecMatchLimit] = kSecMatchLimitOne
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let data = out as? Data else { return nil }
        return try? JSONDecoder().decode(Tokens.self, from: data)
    }

    public func write(_ tokens: Tokens?) {
        lock.lock(); defer { lock.unlock() }
        SecItemDelete(query as CFDictionary)
        guard let tokens, let data = try? JSONEncoder().encode(tokens) else { return }
        var q = query
        q[kSecValueData] = data
        q[kSecAttrAccessible] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        SecItemAdd(q as CFDictionary, nil)
    }
}
