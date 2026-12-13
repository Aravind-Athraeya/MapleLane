import SwiftUI

/// Design tokens in one place.
///
/// The palette is asphalt and maple brick: this app is looked at behind a
/// windshield, often at night, so it is dark by design rather than by
/// following the system. Views reference `Theme.Palette.brick`, never a
/// literal colour, so the whole app re-skins from this file.
public enum Theme {

    public enum Palette {
        public static let asphalt900 = Color(red: 0.082, green: 0.090, blue: 0.102)
        public static let asphalt800 = Color(red: 0.106, green: 0.118, blue: 0.133)
        public static let asphalt700 = Color(red: 0.137, green: 0.153, blue: 0.173)
        public static let asphalt600 = Color(red: 0.180, green: 0.200, blue: 0.227)

        public static let brick      = Color(red: 0.831, green: 0.514, blue: 0.184)
        public static let brickDeep  = Color(red: 0.659, green: 0.361, blue: 0.129)
        public static let mapleRed   = Color(red: 0.761, green: 0.255, blue: 0.169)

        public static let paint      = Color(red: 0.910, green: 0.894, blue: 0.863)
        public static let paintDim   = Color(red: 0.608, green: 0.635, blue: 0.671)
        public static let paintFaint = Color(red: 0.420, green: 0.451, blue: 0.486)
    }

    public enum Spacing {
        public static let xs: CGFloat = 4
        public static let s:  CGFloat = 8
        public static let m:  CGFloat = 16
        public static let l:  CGFloat = 24
        public static let xl: CGFloat = 32
    }

    public enum Radius {
        public static let card: CGFloat = 12
        public static let chip: CGFloat = 4
    }
}

public extension ExperienceBand {
    /// Semantic colour, kept separate from the brick accent so a band never
    /// gets confused with a button.
    var tint: Color {
        switch self {
        case .learning:    return Color(red: 0.878, green: 0.639, blue: 0.227)
        case .building:    return Color(red: 0.788, green: 0.635, blue: 0.294)
        case .established: return Color(red: 0.369, green: 0.608, blue: 0.478)
        case .seasoned:    return Color(red: 0.243, green: 0.549, blue: 0.392)
        }
    }

    var iconName: String {
        switch self {
        case .learning:    return "exclamationmark.triangle.fill"
        case .building:    return "arrow.up.right.circle.fill"
        case .established: return "checkmark.circle.fill"
        case .seasoned:    return "star.circle.fill"
        }
    }
}

public extension CollisionHotspot.Severity {
    var tint: Color {
        switch self {
        case .low:      return Theme.Palette.paintDim
        case .moderate: return Theme.Palette.brick
        case .high:     return Theme.Palette.mapleRed
        }
    }
}

/// Shared card chrome so every screen looks like the same app.
public struct CardModifier: ViewModifier {
    public func body(content: Content) -> some View {
        content
            .padding(Theme.Spacing.m)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(
                RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
                    .fill(Theme.Palette.asphalt700)
            )
            .overlay(
                RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
                    .stroke(Theme.Palette.asphalt600, lineWidth: 1)
            )
    }
}

public extension View {
    func cardStyle() -> some View {
        modifier(CardModifier())
    }
}

/// An uppercase monospaced label, used for every section heading and figure
/// caption. Road signage register.
public struct TokenLabel: View {
    private let text: String
    private let color: Color

    public init(_ text: String, color: Color = Theme.Palette.paintFaint) {
        self.text = text
        self.color = color
    }

    public var body: some View {
        Text(text.uppercased())
            .font(.system(size: 11, weight: .semibold, design: .monospaced))
            .tracking(1.2)
            .foregroundColor(color)
    }
}

/// The band pill shown beside a driver anywhere in the app.
public struct BandChip: View {
    private let band: ExperienceBand
    private let compact: Bool

    public init(_ band: ExperienceBand, compact: Bool = false) {
        self.band = band
        self.compact = compact
    }

    public var body: some View {
        Text(band.displayName.uppercased())
            .font(.system(size: compact ? 9 : 11, weight: .bold, design: .monospaced))
            .tracking(0.8)
            .foregroundColor(Theme.Palette.asphalt900)
            .padding(.horizontal, compact ? 6 : 9)
            .padding(.vertical, compact ? 3 : 4)
            .background(RoundedRectangle(cornerRadius: Theme.Radius.chip).fill(band.tint))
    }
}
