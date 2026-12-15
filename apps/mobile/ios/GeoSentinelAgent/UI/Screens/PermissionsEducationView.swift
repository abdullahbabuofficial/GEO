import SwiftUI

struct PermissionsEducationView: View {
    let onContinue: () -> Void

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                Text("GEO Sentinel Agent")
                    .font(.largeTitle.bold())
                Text("Location sharing is visible, permission-based, and revocable")
                    .font(.title3.weight(.semibold))
                    .foregroundStyle(GeoTheme.seafoam)

                Text(
                    "This app shares your device location with the GEO Sentinel owner only after you enroll and grant Location permission. While tracking is on, iOS shows the blue status-bar / Dynamic Island location indicator so sharing is never silent."
                )
                .font(.body)

                PrivacyBanner(
                    text: "Location signals can be spoofed, blocked, or inaccurate. GEO Sentinel does not claim tamper-proof tracking. You can pause, stop, or revoke enrollment at any time."
                )

                Text("What we ask for")
                    .font(.headline)
                Label("When In Use location — for live presence you start", systemImage: "location")
                Label("Always location — only if you keep sharing in background", systemImage: "location.fill")
                Label("Background Modes → Location updates — documented, not silent", systemImage: "arrow.triangle.2.circlepath")

                Button("I understand — continue to enroll", action: onContinue)
                    .buttonStyle(.borderedProminent)
                    .frame(maxWidth: .infinity)
            }
            .padding(24)
        }
        .background(GeoTheme.mist.ignoresSafeArea())
        .navigationTitle("Permissions")
    }
}
