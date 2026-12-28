import Foundation
import LifeAPI
import SwiftAppKit

/// A calendar day as the API writes it, `YYYY-MM-DD`. Comparing two keys as text orders them by day.
public typealias DayKey = String

/// Which day an instant falls on, read in the person's zone, as life reads every day.
///
/// The zone is the person's `timezone` preference where they set one, and the phone's own otherwise.
public struct PersonCalendar: Sendable {
    public let zone: TimeZone

    public init(zone: TimeZone) {
        self.zone = zone
    }

    private var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = zone
        return calendar
    }

    public func dayKey(of instant: Date) -> DayKey {
        let parts = calendar.dateComponents([.year, .month, .day], from: instant)
        return String(format: "%04d-%02d-%02d", parts.year ?? 0, parts.month ?? 0, parts.day ?? 0)
    }

    /// The half-open window the API reads a day as: its first instant, and the first instant of the next day.
    public func window(of instant: Date) -> (since: Date, until: Date) {
        let start = calendar.startOfDay(for: instant)
        let end = calendar.date(byAdding: .day, value: 1, to: start) ?? start.addingTimeInterval(86_400)
        return (start, end)
    }

    /// How many days `day` is after `today`.
    public func days(from today: DayKey, to day: DayKey) -> Int {
        guard let start = date(of: today), let end = date(of: day) else {
            return 0
        }
        return calendar.dateComponents([.day], from: start, to: end).day ?? 0
    }

    func date(of day: DayKey) -> Date? {
        let parts = day.split(separator: "-").compactMap { Int($0) }
        guard parts.count == 3 else {
            return nil
        }
        return calendar.date(from: DateComponents(year: parts[0], month: parts[1], day: parts[2]))
    }

    /// The instant an event starts: its venue's wall clock, resolved in the venue's own zone.
    public static func instant(of event: Components.Schemas.Event) -> Date? {
        guard let venue = TimeZone(identifier: event.timezone) else {
            return nil
        }
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = venue
        return calendar.date(from: RFC3339DateTranscoder.wallClock(of: event.date))
    }
}
