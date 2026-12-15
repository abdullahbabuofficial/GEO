import Foundation

/// Conceptual DTOs aligned with contracts/schemas/TelemetryPoint.json
public struct TelemetryPointDTO: Codable, Sendable {
    public var type: String
    public var deviceId: String
    public var seq: Int64
    public var recordedAt: String
    public var latitude: Double
    public var longitude: Double
    public var accuracyM: Double?
    public var speedMps: Double?
    public var headingDeg: Double?
    public var altitudeM: Double?
    public var tripId: String?
    public var idempotencyKey: String?

    public init(
        type: String = "telemetry.point",
        deviceId: String,
        seq: Int64,
        recordedAt: String,
        latitude: Double,
        longitude: Double,
        accuracyM: Double? = nil,
        speedMps: Double? = nil,
        headingDeg: Double? = nil,
        altitudeM: Double? = nil,
        tripId: String? = nil,
        idempotencyKey: String? = nil
    ) {
        self.type = type
        self.deviceId = deviceId
        self.seq = seq
        self.recordedAt = recordedAt
        self.latitude = latitude
        self.longitude = longitude
        self.accuracyM = accuracyM
        self.speedMps = speedMps
        self.headingDeg = headingDeg
        self.altitudeM = altitudeM
        self.tripId = tripId
        self.idempotencyKey = idempotencyKey
    }

    enum CodingKeys: String, CodingKey {
        case type
        case deviceId = "device_id"
        case seq
        case recordedAt = "recorded_at"
        case latitude, longitude
        case accuracyM = "accuracy_m"
        case speedMps = "speed_mps"
        case headingDeg = "heading_deg"
        case altitudeM = "altitude_m"
        case tripId = "trip_id"
        case idempotencyKey = "idempotency_key"
    }
}

public struct EnrollmentConfirmResult: Sendable {
    public let deviceId: String
    public let deviceToken: String
}
