import SwiftUI

/// Formats a date as "2 hours ago".
///
/// Pulled into one view so the formatter is created once and every screen
/// phrases time the same way.
public struct RelativeDateText: View {

    private static let formatter: RelativeDateTimeFormatter = {
        let f = RelativeDateTimeFormatter()
        f.unitsStyle = .full
        return f
    }()

    private let date: Date

    public init(_ date: Date) {
        self.date = date
    }

    public var body: some View {
        Text(Self.formatter.localizedString(for: date, relativeTo: Date()))
    }
}
