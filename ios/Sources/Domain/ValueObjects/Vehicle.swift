import Foundation

/// The opt-in descriptor other drivers use to point at your car.
///
/// Colour and body only. A make and model would be more precise and more
/// memorable — and distinctive enough, for an unusual car, to work as a
/// persistent identifier on its own, which would undo the point of rotating
/// the drive session handle. "Silver sedan" picks a car out of a four-way
/// stop and is useless for following anyone home.
///
/// Note where this lives: on a `DriveSession`, never on `Driver`. A descriptor
/// attached to one drive and discarded with it is a different thing from one
/// attached to a person. `PrivacyModelTests` enforces that split.
public struct Vehicle: Equatable {

    public let colour: Colour
    public let body: Body

    public init(colour: Colour, body: Body) {
        self.colour = colour
        self.body = body
    }

    /// What other drivers see: "the silver sedan".
    public var describes: String {
        "the \(colour.displayName) \(body.displayName)"
    }

    public enum Colour: String, CaseIterable, Equatable {
        case silver, white, black, grey, blue, red

        public var displayName: String { rawValue }
    }

    public enum Body: String, CaseIterable, Equatable {
        case sedan, hatchback, suv, pickup, van

        public var displayName: String {
            self == .suv ? "SUV" : rawValue
        }
    }
}

/// One drive, and the only identity other drivers ever see.
public struct DriveSession: Equatable {

    /// The pseudonym. Stable for this drive, retired when it ends.
    ///
    /// This is deliberately not the driver id, and nothing in the app should
    /// store it expecting it to mean anything tomorrow.
    public let id: String
    public let startedAt: Date
    public let expiresAt: Date
    /// How other drivers will refer to you this drive.
    public let describes: String
    /// How long a broadcast stays current, so the app knows how often to send
    /// one without hardcoding an interval.
    public let positionTTL: TimeInterval

    public init(
        id: String,
        startedAt: Date,
        expiresAt: Date,
        describes: String,
        positionTTL: TimeInterval
    ) {
        self.id = id
        self.startedAt = startedAt
        self.expiresAt = expiresAt
        self.describes = describes
        self.positionTTL = positionTTL
    }

    public func isExpired(at moment: Date = Date()) -> Bool {
        moment >= expiresAt
    }

    /// Broadcast interval: comfortably inside the TTL so one dropped request
    /// does not drop you off the map.
    public var broadcastInterval: TimeInterval {
        max(5, positionTTL / 4)
    }
}
