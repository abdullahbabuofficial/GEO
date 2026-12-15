import Combine
import CoreLocation
import Foundation

/// Core Location manager with authorization flows and adaptive sampling hooks.
@MainActor
public final class AgentLocationManager: NSObject, ObservableObject {
    @Published public private(set) var authorizationStatus: CLAuthorizationStatus = .notDetermined
    @Published public private(set) var lastLocation: AgentLocation?
    @Published public private(set) var lastError: String?

    private let manager = CLLocationManager()
    private let sampling: AdaptiveSamplingPolicy
    private var continuation: AsyncStream<AgentLocation>.Continuation?

    public init(sampling: AdaptiveSamplingPolicy = DefaultAdaptiveSampling()) {
        self.sampling = sampling
        super.init()
        self.authorizationStatus = manager.authorizationStatus
        manager.delegate = self
        manager.allowsBackgroundLocationUpdates = false
        manager.pausesLocationUpdatesAutomatically = true
        manager.showsBackgroundLocationIndicator = true
    }

    public func requestAuthorizationIfNeeded() {
        switch manager.authorizationStatus {
        case .notDetermined:
            manager.requestWhenInUseAuthorization()
        case .authorizedWhenInUse:
            // Always is a second, explicit step — never silent.
            manager.requestAlwaysAuthorization()
        default:
            break
        }
    }

    public func locations(samplingContext: SamplingContext) -> AsyncStream<AgentLocation> {
        manager.desiredAccuracy = sampling.desiredAccuracy(context: samplingContext)
        manager.distanceFilter = sampling.distanceFilterMeters(context: samplingContext)
        // Background updates only when Always is granted and tracking is active.
        manager.allowsBackgroundLocationUpdates =
            manager.authorizationStatus == .authorizedAlways
        manager.startUpdatingLocation()

        return AsyncStream { continuation in
            // Finish any previous stream before replacing to avoid leaking consumers.
            self.continuation?.finish()
            self.continuation = continuation
            continuation.onTermination = { [weak self] _ in
                Task { @MainActor in
                    self?.manager.stopUpdatingLocation()
                    self?.manager.allowsBackgroundLocationUpdates = false
                    self?.continuation = nil
                }
            }
        }
    }

    public func stop() {
        manager.stopUpdatingLocation()
        manager.allowsBackgroundLocationUpdates = false
        continuation?.finish()
        continuation = nil
    }
}

extension AgentLocationManager: CLLocationManagerDelegate {
    nonisolated public func locationManagerDidChangeAuthorization(_ manager: CLLocationManager) {
        let status = manager.authorizationStatus
        Task { @MainActor in
            self.authorizationStatus = status
            if status == .denied || status == .restricted {
                self.lastError = "Location permission denied. Tracking is permission-based and revocable in Settings."
            }
        }
    }

    nonisolated public func locationManager(_ manager: CLLocationManager, didUpdateLocations locations: [CLLocation]) {
        guard let loc = locations.last else { return }
        let agent = AgentLocation(
            latitude: loc.coordinate.latitude,
            longitude: loc.coordinate.longitude,
            accuracyM: loc.horizontalAccuracy >= 0 ? loc.horizontalAccuracy : nil,
            speedMps: loc.speed >= 0 ? loc.speed : nil,
            headingDeg: loc.course >= 0 ? loc.course : nil,
            altitudeM: loc.altitude,
            recordedAt: loc.timestamp,
            // iOS does not expose a stable public "isMock" for all sources; treat
            // unlikely accuracy as a soft signal only — never a security guarantee.
            mockLocationSuspected: loc.horizontalAccuracy < 0
        )
        Task { @MainActor in
            self.lastLocation = agent
            self.continuation?.yield(agent)
        }
    }

    nonisolated public func locationManager(_ manager: CLLocationManager, didFailWithError error: Error) {
        Task { @MainActor in
            self.lastError = error.localizedDescription
        }
    }
}
