import CryptoKit
import Foundation

public struct QueuedTripPoint: Codable, Identifiable, Sendable {
    public var id: String
    public var payloadJSON: String
    public var createdAt: Date

    public init(id: String, payloadJSON: String, createdAt: Date) {
        self.id = id
        self.payloadJSON = payloadJSON
        self.createdAt = createdAt
    }
}

/// Offline encrypted trip queue (file-based stub).
/// Points buffered when the ingest WebSocket is unavailable.
public final class EncryptedTripQueue: @unchecked Sendable {
    private let queueURL: URL
    private let lock = NSLock()
    private let key: SymmetricKey

    public init(directory: URL? = nil) {
        let base = directory ?? FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first!
        let dir = base.appendingPathComponent("GeoSentinelAgent/trip_queue", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        self.queueURL = dir.appendingPathComponent("queue.json.enc")
        // Device-local key material scaffold — rotate / wrap with Keychain in production.
        if let existing = try? Data(contentsOf: dir.appendingPathComponent("queue.key")),
           existing.count == 32 {
            self.key = SymmetricKey(data: existing)
        } else {
            let generated = SymmetricKey(size: .bits256)
            let raw = generated.withUnsafeBytes { Data($0) }
            try? raw.write(to: dir.appendingPathComponent("queue.key"), options: .completeFileProtection)
            self.key = generated
        }
    }

    public func enqueue(_ point: QueuedTripPoint) throws {
        lock.lock()
        defer { lock.unlock() }
        var items = try loadUnlocked()
        items.append(point)
        try saveUnlocked(items)
    }

    public func peekBatch(limit: Int = 50) throws -> [QueuedTripPoint] {
        lock.lock()
        defer { lock.unlock() }
        return Array(try loadUnlocked().prefix(limit))
    }

    public func acknowledge(ids: [String]) throws {
        lock.lock()
        defer { lock.unlock() }
        let idSet = Set(ids)
        let remaining = try loadUnlocked().filter { !idSet.contains($0.id) }
        try saveUnlocked(remaining)
    }

    public func pendingCount() throws -> Int {
        lock.lock()
        defer { lock.unlock() }
        return try loadUnlocked().count
    }

    private func loadUnlocked() throws -> [QueuedTripPoint] {
        guard FileManager.default.fileExists(atPath: queueURL.path) else { return [] }
        let sealed = try Data(contentsOf: queueURL)
        let box = try AES.GCM.SealedBox(combined: sealed)
        let plain = try AES.GCM.open(box, using: key)
        return try JSONDecoder().decode([QueuedTripPoint].self, from: plain)
    }

    private func saveUnlocked(_ items: [QueuedTripPoint]) throws {
        let plain = try JSONEncoder().encode(items)
        let sealed = try AES.GCM.seal(plain, using: key)
        guard let combined = sealed.combined else { return }
        try combined.write(to: queueURL, options: [.atomic, .completeFileProtection])
    }
}
