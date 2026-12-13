import SwiftUI

/// iOS 17 ships `ContentUnavailableView` for this. We target iOS 16, so here
/// is the equivalent written by hand.
public struct EmptyStateView: View {

    private let icon: String
    private let title: String
    private let message: String

    public init(icon: String, title: String, message: String) {
        self.icon = icon
        self.title = title
        self.message = message
    }

    public var body: some View {
        VStack(spacing: Theme.Spacing.s) {
            Image(systemName: icon)
                .font(.system(size: 40))
                .foregroundColor(Theme.Palette.brickDeep)
            Text(title)
                .font(.headline)
                .foregroundColor(Theme.Palette.paint)
            Text(message)
                .font(.subheadline)
                .foregroundColor(Theme.Palette.paintDim)
                .multilineTextAlignment(.center)
        }
        .padding(Theme.Spacing.xl)
        .frame(maxWidth: .infinity)
    }
}
