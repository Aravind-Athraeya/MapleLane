import Foundation

/// Whether this build expects the service to require an account.
///
/// The service has an `MAPLELANE_AUTH_MODE` of its own and the app cannot read
/// it, so this is the app's half of the same switch and the two are flipped
/// together. It is an explicit setting rather than something inferred: a
/// client that discovered the answer by making a request and seeing what broke
/// would show a sign-in wall whenever the network was down, and would let
/// somebody straight past it whenever a bug returned the wrong status.
///
/// The default is **off**, matching the service's own default — the device-key
/// scheme is described in the API document as "switched off by default", and
/// accounts did not change that. Development runs against a service with auth
/// off, so a default of on would put a sign-in wall in front of every
/// simulator run of a service that has no `/accounts` endpoint enabled. The
/// cost of this default is the honest one: a release build has to set the
/// variable, and shipping without setting it ships an app with no sign-in.
/// That is why `isRequired` is read in exactly one place, the composition
/// root, where it is visible.
public enum AuthMode: String {

    case off
    case on

    /// Read from the process environment, which an Xcode scheme, a `simctl`
    /// launch and a CI job can all set:
    ///
    ///     MAPLELANE_AUTH_MODE=on
    public static var current: AuthMode {
        let raw = ProcessInfo.processInfo
            .environment["MAPLELANE_AUTH_MODE"]?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased() ?? ""

        // Anything that is not recognisably "on" is off. An unknown value
        // means somebody typed something wrong, and quietly requiring
        // authentication because of a typo is the more confusing failure.
        switch raw {
        case "on", "required", "enforce", "true", "1":
            return .on
        default:
            return .off
        }
    }

    public var isRequired: Bool { self == .on }
}
