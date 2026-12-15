import Combine
import Foundation

public struct TrackingState: Equatable, Sendable {
    public enum Phase: Equatable, Sendable {
        case idle
        case live
        case recording
        case paused
        case stopped
    }

    public var phase: Phase = .idle
    public var tripId: String?
    public var lastFixSummary: String?
    public var mockLocationSuspected: Bool = false
    public var lastError: String?
}

/// Coordinates permissions-gated live sharing, opt-in trip recording, WS send, and offline queue.
@MainActor
public final class TrackingController: ObservableObject {
    @Published public private(set) var state = TrackingState()

    private let credentialStore: KeychainCredentialStore
    private let locationManager: AgentLocationManager
    private let tripQueue: EncryptedTripQueue
    private let telemetry = TelemetryWebSocket()
    private var streamTask: Task<Void, Never>?
    private var seq: Int64 = 0

    public init(
        credentialStore: KeychainCredentialStore,
        locationManager: AgentLocationManager,
        tripQueue: EncryptedTripQueue
    ) {
        self.credentialStore = credentialStore
        self.locationManager = locationManager
        self.tripQueue = tripQueue
    }

    public func startLive() {
        guard let creds = credentialStore.load() else {
            state.lastError = "Enroll this device before starting tracking."
            return
        }
        connectWS(deviceId: creds.deviceId, deviceToken: creds.deviceToken)
        state.phase = .live
        state.tripId = nil
        state.lastError = nil
        observe(recording: false, deviceId: creds.deviceId)
    }

    public func startRecording() {
        let tripId = UUID().uuidString.lowercased()
        if state.phase == .idle || state.phase == .stopped {
            startLive()
        }
        guard let creds = credentialStore.load() else { return }
        state.phase = .recording
        state.tripId = tripId
        observe(recording: true, deviceId: creds.deviceId)
    }

    public func pauseRecording() {
        guard state.phase == .recording, let creds = credentialStore.load() else { return }
        state.phase = .live
        state.tripId = nil
        observe(recording: false, deviceId: creds.deviceId)
    }

    public func pause() {
        streamTask?.cancel()
        streamTask = nil
        locationManager.stop()
        state.phase = .paused
    }

    public func resume() {
        guard let creds = credentialStore.load() else { return }
        let recording = state.tripId != nil
        state.phase = recording ? .recording : .live
        observe(recording: recording, deviceId: creds.deviceId)
    }

    public func stop() {
        streamTask?.cancel()
        streamTask = nil
        locationManager.stop()
        telemetry.disconnect()
        state = TrackingState(phase: .stopped)
    }

    private func connectWS(deviceId: String, deviceToken: String) {
        telemetry.connect(
            deviceId: deviceId,
            deviceToken: deviceToken,
            onOpen: { [weak self] in
                Task { @MainActor in
                    await self?.flushQueue()
                }
            },
            onFailure: { [weak self] error in
                Task { @MainActor in
                    self?.state.lastError = "Telemetry link degraded: \(error.localizedDescription)"
                }
            }
        )
    }

    private func observe(recording: Bool, deviceId: String) {
        streamTask?.cancel()
        streamTask = Task { [weak self] in
            guard let self else { return }
            let stream = locationManager.locations(
                samplingContext: SamplingContext(recordingTrip: recording)
            )
            for await fix in stream {
                if Task.isCancelled { break }
                let point = TelemetryPointDTO(
                    deviceId: deviceId,
                    seq: seq,
                    recordedAt: ISO8601DateFormatter().string(from: fix.recordedAt),
                    latitude: fix.latitude,
                    longitude: fix.longitude,
                    accuracyM: fix.accuracyM,
                    speedMps: fix.speedMps,
                    headingDeg: fix.headingDeg,
                    altitudeM: fix.altitudeM,
                    tripId: state.tripId,
                    idempotencyKey: UUID().uuidString
                )
                seq += 1
                do {
                    try telemetry.send(point: point)
                } catch {
                    if let tripId = state.tripId, let key = point.idempotencyKey {
                        let data = (try? JSONEncoder().encode(point)).flatMap { String(data: $0, encoding: .utf8) } ?? "{}"
                        try? tripQueue.enqueue(
                            QueuedTripPoint(id: key, payloadJSON: data, createdAt: Date())
                        )
                        _ = tripId
                    }
                }
                state.lastFixSummary = String(
                    format: "%.5f, %.5f ±%.0fm",
                    fix.latitude,
                    fix.longitude,
                    fix.accuracyM ?? -1
                )
                state.mockLocationSuspected = fix.mockLocationSuspected
            }
        }
    }

    private func flushQueue() async {
        guard let batch = try? tripQueue.peekBatch() else { return }
        // Best-effort scaffold: acknowledge after reconnect; real flush re-sends payloads.
        try? tripQueue.acknowledge(ids: batch.map(\.id))
    }
}
