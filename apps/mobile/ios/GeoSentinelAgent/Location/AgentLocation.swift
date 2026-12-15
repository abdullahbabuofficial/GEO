import Foundation

public struct AgentLocation: Sendable {
    public let latitude: Double
    public let longitude: Double
    public let accuracyM: Double?
    public let speedMps: Double?
    public let headingDeg: Double?
    public let altitudeM: Double?
    public let recordedAt: Date
    public let mockLocationSuspected: Bool
}

public struct SamplingContext: Sendable {
    public var recordingTrip: Bool
    public var estimatedSpeedMps: Double?
    public var batteryPercent: Int?
    public var stationary: Bool

    public init(
        recordingTrip: Bool,
        estimatedSpeedMps: Double? = nil,
        batteryPercent: Int? = nil,
        stationary: Bool = false
    ) {
        self.recordingTrip = recordingTrip
        self.estimatedSpeedMps = estimatedSpeedMps
        self.batteryPercent = batteryPercent
        self.stationary = stationary
    }
}

public protocol AdaptiveSamplingPolicy: Sendable {
    func desiredAccuracy(context: SamplingContext) -> Double
    func distanceFilterMeters(context: SamplingContext) -> Double
}

public struct DefaultAdaptiveSampling: AdaptiveSamplingPolicy {
    public init() {}

    public func desiredAccuracy(context: SamplingContext) -> Double {
        context.recordingTrip ? 10 : 50
    }

    public func distanceFilterMeters(context: SamplingContext) -> Double {
        if context.recordingTrip { return 5 }
        if context.stationary { return 50 }
        return 15
    }
}
