import SwiftUI
import GeoSentinelAgent

/// Thin `@main` host for an Xcode Application target.
/// Create an iOS App target on macOS that depends on the GeoSentinelAgent package
/// and compiles this file (or an equivalent) as the entry point.
@main
struct GeoSentinelAgentAppHost: App {
    var body: some Scene {
        WindowGroup {
            GeoSentinelAgentRoot()
        }
    }
}
