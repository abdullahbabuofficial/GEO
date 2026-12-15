import SwiftUI

struct EnrollView: View {
    @EnvironmentObject private var appModel: AppModel
    let onEnrolled: () -> Void

    @State private var token = ""
    @State private var deviceLabel = ""
    @State private var busy = false
    @State private var error: String?

    private let client = EnrollmentClient()

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                Text("Enroll this device")
                    .font(.title2.bold())
                Text(
                    "Enter the enrollment code from the owner console (or paste a QR payload). Enrollment binds this device; tracking stays off until you start it."
                )
                .font(.body)

                PrivacyBanner(
                    text: "Enrollment is revocable by the owner and by clearing credentials here. Sharing location requires a separate, explicit Start action."
                )

                TextField("Enrollment code / QR token", text: $token)
                    .textInputAutocapitalization(.characters)
                    .autocorrectionDisabled()
                    .textFieldStyle(.roundedBorder)
                    .disabled(busy)

                TextField("Device label (optional)", text: $deviceLabel)
                    .textFieldStyle(.roundedBorder)
                    .disabled(busy)

                if let error {
                    Text(error).foregroundStyle(.red)
                }

                Button {
                    Task { await confirm() }
                } label: {
                    if busy {
                        ProgressView()
                            .frame(maxWidth: .infinity)
                    } else {
                        Text("Confirm enrollment")
                            .frame(maxWidth: .infinity)
                    }
                }
                .buttonStyle(.borderedProminent)
                .disabled(busy)

                Text("QR scanning: scaffold accepts pasted QR payload text. Wire AVFoundation later.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            .padding(24)
        }
        .background(GeoTheme.mist.ignoresSafeArea())
        .navigationTitle("Enroll")
    }

    @MainActor
    private func confirm() async {
        guard !token.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            error = "Paste an enrollment code first."
            return
        }
        busy = true
        error = nil
        defer { busy = false }
        do {
            let result = try await client.confirmEnrollment(
                enrollmentToken: token.trimmingCharacters(in: .whitespacesAndNewlines),
                deviceLabel: deviceLabel.isEmpty ? nil : deviceLabel
            )
            try appModel.credentialStore.save(
                DeviceCredentials(
                    deviceId: result.deviceId,
                    deviceToken: result.deviceToken,
                    label: deviceLabel.isEmpty ? "iOS agent" : deviceLabel
                )
            )
            onEnrolled()
        } catch {
            self.error = error.localizedDescription
        }
    }
}
