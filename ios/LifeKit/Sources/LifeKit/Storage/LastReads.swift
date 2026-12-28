import Foundation

/// A list as a screen last read it, and when.
public struct LastRead<Value: Codable & Sendable>: Codable, Sendable {
    public var value: Value
    public let readAt: Date

    public init(value: Value, readAt: Date) {
        self.value = value
        self.readAt = readAt
    }
}

/// The last list each screen read, one JSON file per list, kept so a screen whose read fails shows what it read
/// before with its time, and the app opens in the person's theme before any request answers.
public struct LastReads: Sendable {
    public let directory: URL

    public init(directory: URL) {
        self.directory = directory
    }

    /// The store in the app's own Application Support directory.
    public static func inApplicationSupport() -> LastReads {
        let base =
            FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        return LastReads(directory: base.appending(path: "last-reads", directoryHint: .isDirectory))
    }

    public func load<Value: Codable & Sendable>(_ name: String, as type: Value.Type = Value.self) -> LastRead<Value>? {
        guard let data = try? Data(contentsOf: file(name)) else {
            return nil
        }
        return try? JSONDecoder().decode(LastRead<Value>.self, from: data)
    }

    /// Keeps the list. A write that fails leaves the previous one, which is still a list the person saw.
    public func save<Value: Codable & Sendable>(_ value: Value, as name: String, at readAt: Date) {
        do {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            try JSONEncoder().encode(LastRead(value: value, readAt: readAt)).write(to: file(name), options: .atomic)
        } catch {
            return
        }
    }

    public func clear() {
        try? FileManager.default.removeItem(at: directory)
    }

    private func file(_ name: String) -> URL {
        directory.appending(path: "\(name).json")
    }
}

/// A list a screen shows, from its latest read, with the failure where the latest read failed.
public struct ShownList<Value: Codable & Sendable>: Sendable {
    /// The list from the last read that succeeded, this run or an earlier one.
    public var last: LastRead<Value>?
    /// Why the latest read failed, or nil where it succeeded.
    public var failure: String?
    public var isLoading: Bool

    public init(last: LastRead<Value>? = nil) {
        self.last = last
        self.failure = nil
        self.isLoading = last == nil
    }

    public var value: Value? { last?.value }
}
