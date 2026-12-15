import Foundation

/// Scaffold for authenticated /ws/v1/telemetry.
public final class TelemetryWebSocket: NSObject, URLSessionWebSocketDelegate, @unchecked Sendable {
    public var wsBase: URL
    private var task: URLSessionWebSocketTask?
    private var session: URLSession!
    private var onOpen: (() -> Void)?
    private var onFailure: ((Error) -> Void)?

    public init(wsBase: URL = URL(string: "wss://localhost/ws/v1/telemetry")!) {
        self.wsBase = wsBase
        super.init()
        self.session = URLSession(configuration: .default, delegate: self, delegateQueue: nil)
    }

    public func connect(
        deviceId: String,
        deviceToken: String,
        onOpen: @escaping () -> Void,
        onFailure: @escaping (Error) -> Void
    ) {
        disconnect()
        self.onOpen = onOpen
        self.onFailure = onFailure
        var request = URLRequest(url: wsBase)
        request.setValue("Bearer \(deviceToken)", forHTTPHeaderField: "Authorization")
        request.setValue(deviceId, forHTTPHeaderField: "X-Geo-Device-Id")
        let task = session.webSocketTask(with: request)
        self.task = task
        task.resume()
        receiveLoop()
    }

    public func send(point: TelemetryPointDTO) throws {
        guard let task else { throw TelemetryError.notConnected }
        let data = try JSONEncoder().encode(point)
        guard let text = String(data: data, encoding: .utf8) else { throw TelemetryError.encode }
        task.send(.string(text)) { [weak self] error in
            if let error { self?.onFailure?(error) }
        }
    }

    public func disconnect() {
        task?.cancel(with: .goingAway, reason: nil)
        task = nil
    }

    private func receiveLoop() {
        task?.receive { [weak self] result in
            switch result {
            case .failure(let error):
                self?.onFailure?(error)
            case .success:
                self?.receiveLoop()
            }
        }
    }

    public func urlSession(
        _ session: URLSession,
        webSocketTask: URLSessionWebSocketTask,
        didOpenWithProtocol protocol: String?
    ) {
        onOpen?()
    }
}

public enum TelemetryError: Error {
    case notConnected
    case encode
}
