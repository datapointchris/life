import Foundation
import OpenAPIRuntime

/// Reads and writes every `date-time` field the way life's API sends it.
///
/// The API writes instants as RFC 3339 with microseconds, or with none where the microseconds are zero, so the
/// runtime's default ISO 8601 transcoder refuses most of them. An event's `date` is a wall clock at its venue with no
/// offset at all. That reading is decoded as if it were UTC, so ``wallClock(of:)`` gives the reading back unchanged,
/// and the event's own zone then resolves it.
public struct LifeDateTranscoder: DateTranscoder {
    public init() {}

    public func encode(_ date: Date) throws -> String {
        date.formatted(Date.ISO8601FormatStyle(includingFractionalSeconds: true, timeZone: .gmt))
    }

    public func decode(_ text: String) throws -> Date {
        guard let date = Self.parse(text) else {
            throw DecodingError.dataCorrupted(
                .init(codingPath: [], debugDescription: "\(text) is not an RFC 3339 date-time"))
        }
        return date
    }

    /// The year, month, day, hour, minute and second a naive reading carried, which ``decode(_:)`` read as UTC.
    public static func wallClock(of date: Date) -> DateComponents {
        utc.dateComponents([.year, .month, .day, .hour, .minute, .second], from: date)
    }

    private static let utc: Calendar = {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        return calendar
    }()

    static func parse(_ text: String) -> Date? {
        let pattern = /(\d{4})-(\d{2})-(\d{2})[T ](\d{2}):(\d{2}):(\d{2})(\.\d+)?(Z|z|[+-]\d{2}:?\d{2})?/
        guard let match = text.wholeMatch(of: pattern) else {
            return nil
        }
        let parts = DateComponents(
            year: Int(match.1), month: Int(match.2), day: Int(match.3),
            hour: Int(match.4), minute: Int(match.5), second: Int(match.6)
        )
        guard var date = utc.date(from: parts) else {
            return nil
        }
        if let fraction = match.7, let seconds = Double("0" + fraction) {
            date += seconds
        }
        if let zone = match.8, zone != "Z", zone != "z" {
            let digits = zone.dropFirst().filter(\.isNumber)
            guard let hours = Int(digits.prefix(2)), let minutes = Int(digits.suffix(2)) else {
                return nil
            }
            let offset = TimeInterval(hours * 3600 + minutes * 60)
            date -= zone.hasPrefix("-") ? -offset : offset
        }
        return date
    }
}
