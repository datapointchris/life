import Foundation

/// One row of Coming up: a countdown on its day, or an event at its venue's time.
public struct ComingUpRow: Sendable, Hashable, Identifiable {
    public enum Kind: String, Sendable, Hashable {
        case countdown
        case event
    }

    public var id: String { "\(kind.rawValue)-\(number)" }
    public let kind: Kind
    public let number: Int
    public let name: String
    /// The day it falls on, read in the person's zone.
    public let day: DayKey
    /// When an event starts. A countdown has no time, so it opens its day.
    public let starts: Date?
    public let attending: Bool

    /// How far off the row's day is, in the words a glance reads fastest: Today, Tomorrow, or a count of days.
    public func whenText(today: DayKey, calendar: PersonCalendar) -> String {
        switch calendar.days(from: today, to: day) {
        case 0: "Today"
        case 1: "Tomorrow"
        case let days: "\(days) days"
        }
    }

    /// The countdowns from today on and the events not yet started, ordered by day and then by time.
    static func merge(
        countdowns: [Countdown], events: [Event], today: DayKey, now: Date, calendar: PersonCalendar, shown: Int
    ) -> [ComingUpRow] {
        var rows = countdowns.filter { $0.dueDate >= today }.map {
            ComingUpRow(kind: .countdown, number: $0.id, name: $0.name, day: $0.dueDate, starts: nil, attending: false)
        }
        for event in events {
            // How long until an event is a question about the instant, so its wall clock resolves first.
            guard let starts = PersonCalendar.instant(of: event), starts >= now else { continue }
            rows.append(
                ComingUpRow(
                    kind: .event, number: event.id, name: event.name, day: calendar.dayKey(of: starts), starts: starts,
                    attending: event.attending))
        }
        return Array(
            rows.sorted { a, b in
                if a.day != b.day { return a.day < b.day }
                return (a.starts ?? .distantPast) < (b.starts ?? .distantPast)
            }
            .prefix(shown))
    }
}
