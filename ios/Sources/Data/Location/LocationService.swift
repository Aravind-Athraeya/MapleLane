import CoreLocation
import Foundation

/// Where the phone actually is.
///
/// Until v0.4.0 every screen used a `Coordinate.mountHope` constant. This is
/// the one file in the app that talks to Core Location, so the Domain keeps
/// its plain two-doubles `Coordinate` and nothing above this layer imports
/// CoreLocation — the same arrangement `CoordinateBridge` has for MapKit.
///
/// `whenInUse` only, deliberately. Background location would let the app
/// broadcast a position while the driver believes they have stopped, which is
/// the "only while moving" rule broken quietly. If Drive mode ever needs to
/// survive a locked screen, that is a conversation and a new usage string,
/// not a flag flipped here.
@MainActor
public final class LocationService: NSObject, ObservableObject {

    public enum Authorization: Equatable {
        case notDetermined
        case denied
        case authorized
    }

    @Published public private(set) var authorization: Authorization = .notDetermined
    @Published public private(set) var current: Coordinate?
    /// The last error worth telling a driver about.
    @Published public private(set) var failure: String?

    private let manager: CLLocationManager
    private var updates: [(Coordinate) -> Void] = []

    public init(manager: CLLocationManager = CLLocationManager()) {
        self.manager = manager
        super.init()
        self.manager.delegate = self
        // Ten metres of movement is plenty for "which lane, which junction"
        // and avoids waking the app for every GPS jitter at a red light.
        self.manager.desiredAccuracy = kCLLocationAccuracyNearestTenMeters
        self.manager.distanceFilter = 10
        self.authorization = Self.map(manager.authorizationStatus)
    }

    /// Asks for permission if it has not been asked yet.
    public func requestAuthorization() {
        guard manager.authorizationStatus == .notDetermined else { return }
        manager.requestWhenInUseAuthorization()
    }

    /// Starts delivering positions. Safe to call repeatedly.
    public func start() {
        guard authorization == .authorized else {
            requestAuthorization()
            return
        }
        manager.startUpdatingLocation()
    }

    public func stop() {
        manager.stopUpdatingLocation()
    }

    /// Registers a closure called on every new fix.
    public func onUpdate(_ handler: @escaping (Coordinate) -> Void) {
        updates.append(handler)
        if let current {
            handler(current)
        }
    }

    /// The best position available right now.
    ///
    /// Falls back to Mount Hope so a screen always has somewhere to centre —
    /// but `isUsingFallback` says so, because a map silently showing the wrong
    /// city is worse than one that admits it has no fix yet.
    public var bestEffort: Coordinate { current ?? .mountHope }

    public var isUsingFallback: Bool { current == nil }

    private static func map(_ status: CLAuthorizationStatus) -> Authorization {
        switch status {
        case .notDetermined:
            return .notDetermined
        case .restricted, .denied:
            return .denied
        case .authorizedAlways, .authorizedWhenInUse:
            return .authorized
        @unknown default:
            return .denied
        }
    }
}

extension LocationService: CLLocationManagerDelegate {

    public nonisolated func locationManager(
        _ manager: CLLocationManager,
        didUpdateLocations locations: [CLLocation]
    ) {
        guard let last = locations.last else { return }
        let coordinate = Coordinate(
            latitude: last.coordinate.latitude,
            longitude: last.coordinate.longitude
        )
        Task { @MainActor [weak self] in
            guard let self else { return }
            self.current = coordinate
            self.failure = nil
            self.updates.forEach { $0(coordinate) }
        }
    }

    public nonisolated func locationManager(
        _ manager: CLLocationManager,
        didFailWithError error: Error
    ) {
        Task { @MainActor [weak self] in
            // A transient failure while a fix already exists is not worth
            // telling the driver about; the old position is still broadly
            // right and a message would be noise.
            guard let self, self.current == nil else { return }
            self.failure = "Could not get a location fix."
        }
    }

    public nonisolated func locationManagerDidChangeAuthorization(
        _ manager: CLLocationManager
    ) {
        let status = manager.authorizationStatus
        Task { @MainActor [weak self] in
            guard let self else { return }
            self.authorization = Self.map(status)
            if self.authorization == .authorized {
                self.manager.startUpdatingLocation()
            }
        }
    }
}
