import Foundation

/// Device-side enrollment confirm against POST /api/v1/devices/enroll/confirm.
public struct EnrollmentClient: Sendable {
    public var apiBase: URL
    public var session: URLSession

    public init(
        apiBase: URL = URL(string: "https://localhost/api/v1")!,
        session: URLSession = .shared
    ) {
        self.apiBase = apiBase
        self.session = session
    }

    public func confirmEnrollment(
        enrollmentToken: String,
        deviceLabel: String?
    ) async throws -> EnrollmentConfirmResult {
        var request = URLRequest(url: apiBase.appendingPathComponent("devices/enroll/confirm"))
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("application/json", forHTTPHeaderField: "Accept")

        var body: [String: Any] = [
            "enrollment_token": enrollmentToken,
            "platform": "ios",
        ]
        if let deviceLabel, !deviceLabel.isEmpty {
            body["device_label"] = deviceLabel
        }
        request.httpBody = try JSONSerialization.data(withJSONObject: body)

        do {
            let (data, response) = try await session.data(for: request)
            guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
                throw EnrollmentError.http
            }
            let json = try JSONSerialization.jsonObject(with: data) as? [String: Any]
            guard
                let deviceId = json?["device_id"] as? String,
                let deviceToken = json?["device_token"] as? String
            else {
                throw EnrollmentError.malformed
            }
            return EnrollmentConfirmResult(deviceId: deviceId, deviceToken: deviceToken)
        } catch let error as EnrollmentError {
            throw error
        } catch {
            #if DEBUG
            // DEBUG-only offline UI scaffold for transport failures.
            if error is URLError {
                let uuid = UUID(uuidString: deterministicUUID(from: enrollmentToken)) ?? UUID()
                return EnrollmentConfirmResult(
                    deviceId: uuid.uuidString.lowercased(),
                    deviceToken: "scaffold-\(enrollmentToken.prefix(12))"
                )
            }
            #endif
            throw error
        }
    }

    private func deterministicUUID(from token: String) -> String {
        // Non-cryptographic placeholder for offline scaffold IDs.
        let hash = token.utf8.reduce(into: UInt64(5381)) { $0 = ($0 << 5) &+ $0 &+ UInt64($1) }
        return String(format: "%08x-0000-4000-8000-%012llx", UInt32(truncatingIfNeeded: hash), hash)
    }
}

public enum EnrollmentError: Error {
    case http
    case malformed
}
