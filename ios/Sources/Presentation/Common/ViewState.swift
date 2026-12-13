import Foundation

/// The four states any loaded screen can be in.
///
/// Modelling this as one enum makes the impossible states impossible: a screen
/// cannot be loading and failed at the same time, which is easy to do by
/// accident with separate `isLoading` and `errorMessage` properties.
public enum ViewState<Value> {
    case idle
    case loading
    case loaded(Value)
    case failed(String)

    public var value: Value? {
        if case .loaded(let value) = self { return value }
        return nil
    }

    public var isLoading: Bool {
        if case .loading = self { return true }
        return false
    }
}
