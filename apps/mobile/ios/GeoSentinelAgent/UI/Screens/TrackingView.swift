import SwiftUI

struct TrackingView: View {
    @EnvironmentObject private var appModel: AppModel
    @EnvironmentObject private var tracking: TrackingController
    let onReEnroll: () -> Void

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                Text("Tracking")
                    .font(.title2.bold())

                if let creds = appModel.credentialStore.load() {
                    Text("Device: \(creds.label)")
                        .font(.subheadline)
                }

                Text(statusCopy)
                    .font(.headline)

                PrivacyBanner(
                    text: "While tracking is active, iOS shows the system location indicator. Pause or stop anytime. Trip history is recorded only when you explicitly turn recording on. This agent does not claim tamper-proof or guaranteed location accuracy."
                )

                if tracking.state.mockLocationSuspected {
                    Text("Possible simulated / spoofed location. Trust systems may flag this sample.")
                        .foregroundStyle(GeoTheme.amber)
                }

                controls

                TripRecordingIndicator(
                    recording: tracking.state.phase == .recording,
                    enabled: [.live, .recording, .paused].contains(tracking.state.phase),
                    onToggle: {
                        if tracking.state.phase == .recording {
                            tracking.pauseRecording()
                        } else {
                            appModel.locationManager.requestAuthorizationIfNeeded()
                            tracking.startRecording()
                        }
                    }
                )

                if let err = tracking.state.lastError {
                    Text(err).foregroundStyle(.red)
                }

                if let summary = tracking.state.lastFixSummary {
                    Text(summary)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }

                Button("Clear enrollment credentials", role: .destructive, action: onReEnroll)
            }
            .padding(24)
        }
        .background(GeoTheme.mist.ignoresSafeArea())
        .navigationTitle("Tracking")
    }

    private var statusCopy: String {
        switch tracking.state.phase {
        case .idle: return "Idle — not sharing"
        case .live: return "Live — volatile presence (≤90s TTL on server)"
        case .recording: return "Live + trip recording (opt-in durable points)"
        case .paused: return "Paused — no new points until resume"
        case .stopped: return "Stopped — live keys should clear server-side"
        }
    }

    @ViewBuilder
    private var controls: some View {
        let phase = tracking.state.phase
        HStack(spacing: 12) {
            switch phase {
            case .idle, .stopped:
                Button("Start live") {
                    appModel.locationManager.requestAuthorizationIfNeeded()
                    tracking.startLive()
                }
                .buttonStyle(.borderedProminent)
            case .live, .recording:
                Button("Pause") { tracking.pause() }
                    .buttonStyle(.bordered)
                Button("Stop", role: .destructive) { tracking.stop() }
            case .paused:
                Button("Resume") {
                    appModel.locationManager.requestAuthorizationIfNeeded()
                    tracking.resume()
                }
                .buttonStyle(.borderedProminent)
                Button("Stop", role: .destructive) { tracking.stop() }
            }
        }
    }
}

struct TripRecordingIndicator: View {
    let recording: Bool
    let enabled: Bool
    let onToggle: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                if recording {
                    Image(systemName: "record.circle.fill")
                        .foregroundStyle(.red)
                    Text("Trip recording ON").font(.headline)
                } else {
                    Text("Trip recording OFF").font(.headline)
                }
                Spacer()
                Button(recording ? "Pause recording" : "Start recording", action: onToggle)
                    .disabled(!enabled)
            }
            Text("Trip points are stored only when recording is explicitly on. Live presence alone is volatile.")
                .font(.caption)
                .foregroundStyle(.secondary)
        }
    }
}
