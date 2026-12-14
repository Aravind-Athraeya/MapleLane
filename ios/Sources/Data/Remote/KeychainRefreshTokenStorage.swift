import Foundation
import Security

/// The refresh token, in the iOS Keychain.
///
/// `kSecClassGenericPassword` with a fixed service and account, so there is
/// exactly one item and writing twice replaces rather than accumulates.
///
/// **Accessibility is `kSecAttrAccessibleAfterFirstUnlock`.** The three
/// candidates and what each costs:
///
/// - `WhenUnlocked` is stricter and would be wrong here. The app refreshes in
///   the background — a drive session broadcasting a position, a profile
///   fetched on a `BGAppRefreshTask` — and a locked phone would fail that
///   refresh, which this code answers by signing the person out. Losing a
///   session because a phone was in a pocket is not a security win.
/// - `Always` is deprecated and survives a restore onto another device.
/// - `AfterFirstUnlock` keeps the token encrypted until the owner has unlocked
///   the phone at least once since boot, which defeats the attack this is
///   actually about: a powered-off phone whose storage is read directly.
///
/// `ThisDeviceOnly` is deliberately *not* added. Without it the item travels
/// in an encrypted iCloud Keychain backup, so replacing a phone keeps the
/// session — which is one of the reasons accounts were added at all. The cost
/// is that the token exists in one more place, protected by the owner's iCloud
/// security rather than only by this device's hardware. Flip it by adding
/// `kSecAttrSynchronizable: false` and the `ThisDeviceOnly` variant if that
/// trade stops being worth it.
public final class KeychainRefreshTokenStorage: RefreshTokenStorage {

    /// A reverse-DNS service name, because the Keychain is shared by every
    /// app signed with the same team and a generic name collides.
    private let service: String
    private let account: String

    /// The last status the Keychain returned, so a caller can say *why* it
    /// could not store something rather than silently behaving as if it had.
    public private(set) var lastStatus: OSStatus = errSecSuccess

    public init(service: String = "ca.maplelane.app", account: String = "refresh-token") {
        self.service = service
        self.account = account
    }

    public func read() -> String? {
        var query = baseQuery
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne

        var item: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &item)
        lastStatus = status

        guard status == errSecSuccess,
              let data = item as? Data,
              let token = String(data: data, encoding: .utf8),
              !token.isEmpty
        else {
            return nil
        }
        return token
    }

    public func write(_ token: String) {
        let data = Data(token.utf8)

        // Try an update first. Delete-then-add would also work and is the
        // common recipe, but it leaves a window with no token at all, and a
        // crash inside that window signs the person out for no reason.
        let update: [String: Any] = [kSecValueData as String: data]
        var status = SecItemUpdate(baseQuery as CFDictionary, update as CFDictionary)

        if status == errSecItemNotFound {
            var insert = baseQuery
            insert[kSecValueData as String] = data
            insert[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
            status = SecItemAdd(insert as CFDictionary, nil)
        }

        // Never log the token. The status is safe to record and is the only
        // thing worth knowing when this goes wrong.
        lastStatus = status
    }

    public func clear() {
        lastStatus = SecItemDelete(baseQuery as CFDictionary)
    }

    private var baseQuery: [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
    }
}

public extension KeychainRefreshTokenStorage {

    /// True when this process can actually use the Keychain.
    ///
    /// A unit-test bundle with no host application has no keychain access
    /// group, and every `SecItem` call fails with `errSecMissingEntitlement`
    /// (-34018). That is a property of how the tests are run — `Tests/` has no
    /// `TEST_HOST` by design, so the suite does not launch a simulator — and
    /// not of this code. Tests that need storage use
    /// `InMemoryRefreshTokenStorage`; the one test that exercises the real
    /// Keychain checks this first and skips rather than reporting a pass it
    /// did not earn.
    /// Static, and against a throwaway account name, so asking the question
    /// cannot destroy a real session as a side effect.
    static var isAvailable: Bool {
        let probeValue = "maplelane-keychain-probe"
        let probe = KeychainRefreshTokenStorage(account: "keychain-probe")
        probe.write(probeValue)
        guard probe.lastStatus == errSecSuccess else { return false }
        let readBack = probe.read()
        probe.clear()
        return readBack == probeValue
    }
}
