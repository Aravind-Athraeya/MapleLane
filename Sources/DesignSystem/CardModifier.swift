import SwiftUI

/// Shared card chrome so every screen looks like the same app.
public struct CardModifier: ViewModifier {

    public func body(content: Content) -> some View {
        content
            .padding(Theme.Spacing.m)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(
                RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
                    .fill(Color(.secondarySystemGroupedBackground))
            )
    }
}

public extension View {
    func cardStyle() -> some View {
        modifier(CardModifier())
    }
}
