import SwiftUI

/// SPM / shared library root. Host app targets should wrap this in `@main struct …: App`.
public struct GeoSentinelAgentRoot: View {
    @StateObject private var appModel = AppModel()

    public init() {}

    public var body: some View {
        RootView()
            .environmentObject(appModel)
            .environmentObject(appModel.trackingController)
    }
}

struct RootView: View {
    @EnvironmentObject private var appModel: AppModel

    var body: some View {
        NavigationStack {
            switch appModel.route {
            case .permissions:
                PermissionsEducationView(
                    onContinue: { appModel.route = .enroll }
                )
            case .enroll:
                EnrollView(
                    onEnrolled: { appModel.route = .tracking }
                )
            case .tracking:
                TrackingView(
                    onReEnroll: {
                        appModel.trackingController.stop()
                        try? appModel.credentialStore.clear()
                        appModel.route = .enroll
                    }
                )
            }
        }
        .tint(GeoTheme.seafoam)
    }
}

@MainActor
final class AppModel: ObservableObject {
    enum Route {
        case permissions
        case enroll
        case tracking
    }

    @Published var route: Route
    let credentialStore: KeychainCredentialStore
    let tripQueue: EncryptedTripQueue
    let trackingController: TrackingController
    let locationManager: AgentLocationManager

    init() {
        let store = KeychainCredentialStore()
        let queue = EncryptedTripQueue()
        let location = AgentLocationManager()
        self.credentialStore = store
        self.tripQueue = queue
        self.locationManager = location
        self.trackingController = TrackingController(
            credentialStore: store,
            locationManager: location,
            tripQueue: queue
        )
        self.route = store.load() == nil ? .permissions : .tracking
    }
}
