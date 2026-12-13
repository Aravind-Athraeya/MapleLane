import SwiftUI

/// Design tokens in one place.
///
/// Views reference `Theme.Color.urgent` rather than literal colours, so the
/// palette can change in one file and the whole app follows. The maple palette
/// nods to the app's name: a warm red, a deep green, and a sand background.
public enum Theme {

    public enum Palette {
        public static let maple     = SwiftUI.Color(red: 0.78, green: 0.22, blue: 0.18)
        public static let pine      = SwiftUI.Color(red: 0.13, green: 0.35, blue: 0.28)
        public static let amber     = SwiftUI.Color(red: 0.85, green: 0.58, blue: 0.16)
        public static let slate     = SwiftUI.Color(red: 0.27, green: 0.30, blue: 0.34)

        public static let urgent    = maple
        public static let caution   = amber
        public static let calm      = pine
    }

    public enum Spacing {
        public static let xs: CGFloat = 4
        public static let s:  CGFloat = 8
        public static let m:  CGFloat = 16
        public static let l:  CGFloat = 24
        public static let xl: CGFloat = 32
    }

    public enum Radius {
        public static let card: CGFloat = 14
        public static let pill: CGFloat = 999
    }
}

public extension SafetyAlert.Severity {
    var tint: SwiftUI.Color {
        switch self {
        case .urgent:      return Theme.Palette.urgent
        case .caution:     return Theme.Palette.caution
        case .information: return Theme.Palette.calm
        }
    }

    var iconName: String {
        switch self {
        case .urgent:      return "exclamationmark.triangle.fill"
        case .caution:     return "exclamationmark.circle.fill"
        case .information: return "info.circle.fill"
        }
    }

    var displayName: String {
        switch self {
        case .urgent:      return "Urgent"
        case .caution:     return "Caution"
        case .information: return "Information"
        }
    }
}

public extension Incident.Kind {
    var iconName: String {
        switch self {
        case .theft:              return "car.fill"
        case .vandalism:          return "hammer.fill"
        case .suspiciousActivity: return "eye.fill"
        case .packageTheft:       return "shippingbox.fill"
        case .other:              return "mappin.circle.fill"
        }
    }

    var tint: SwiftUI.Color {
        switch self {
        case .theft, .packageTheft: return Theme.Palette.maple
        case .vandalism:            return Theme.Palette.amber
        case .suspiciousActivity:   return Theme.Palette.slate
        case .other:                return Theme.Palette.pine
        }
    }
}

public extension SafetyAlert.Source {
    var displayName: String {
        switch self {
        case .policeService(let name): return name
        case .neighbour(let name):     return "\(name) (neighbour)"
        case .watchCoordinator:        return "Watch coordinator"
        }
    }
}
