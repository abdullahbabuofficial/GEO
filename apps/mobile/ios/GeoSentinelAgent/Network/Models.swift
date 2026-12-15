import Foundation

/// Conceptual DTOs aligned with contracts/schemas/TelemetryPoint.json
public struct TelemetryPointDTO: Codable, Sendable {
    public var type: String = "telemetry.point"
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
