import Foundation
import LifeAPI
import Observation
import OpenAPIRuntime
import SwiftAppKit

/// The look and the calendar the person's preferences name, read from the API the web app reads them from.
///
/// The preferences last read are kept, so the app opens in the person's theme before any request answers.
@MainActor
@Observable
public final class AppearanceModel {
    /// The preferences that shape the screens, as `GET /api/v1/users/me` carries them.
    public struct Preferences: Codable, Sendable, Hashable {
        public var look: LookPreferences
        /// The IANA zone the person reads days in, where they set one.
        public var timezone: String?
    }

    public private(set) var look: Look
    public private(set) var calendar: PersonCalendar
    public private(set) var failure: String?

    @ObservationIgnored private let api: any APIProtocol
    @ObservationIgnored private let lastReads: LastReads
    @ObservationIgnored private let catalog: ThemeCatalog
    @ObservationIgnored private let now: @Sendable () -> Date
    @ObservationIgnored public var onSignInEnded: @MainActor () -> Void = {}

    static let lastReadName = "preferences"

    public init(
        api: any APIProtocol,
        lastReads: LastReads,
        catalog: ThemeCatalog = .webApp,
        now: @escaping @Sendable () -> Date = { Date() }
    ) {
        self.api = api
        self.lastReads = lastReads
        self.catalog = catalog
        self.now = now
        let kept = lastReads.load(Self.lastReadName, as: Preferences.self)?.value
        look = catalog.look(for: kept?.look ?? LookPreferences())
        calendar = PersonCalendar(zone: kept?.timezone.flatMap(TimeZone.init(identifier:)) ?? .current)
    }

    /// Goes back to the default look and the phone's zone, once the session has cleared the kept preferences.
    public func forgetKeptLists() {
        look = catalog.look(for: LookPreferences())
        calendar = PersonCalendar(zone: .current)
        failure = nil
    }

    public func read() async {
        do {
            let preferences = try Self.preferences(in: try await api.person().preferences)
            look = catalog.look(for: preferences.look)
            calendar = PersonCalendar(zone: preferences.timezone.flatMap(TimeZone.init(identifier:)) ?? .current)
            failure = nil
            lastReads.save(preferences, as: Self.lastReadName, at: now())
        } catch {
            failure = FailureText.of(error, signInEnded: onSignInEnded)
        }
    }

    /// The fields the look and the calendar read. The API types the preferences as any object, so each field is
    /// read only where it holds the type the web app reads it as.
    static func preferences(in container: OpenAPIValueContainer) throws -> Preferences {
        let object = try JSONDecoder().decode(PreferenceFields.self, from: JSONEncoder().encode(container))
        return Preferences(
            look: LookPreferences(themeID: object.themeColor, fontID: object.fontFamily, accentHue: object.customAccentHue),
            timezone: object.timezone)
    }

    private struct PreferenceFields: Decodable {
        var themeColor: String?
        var fontFamily: String?
        var customAccentHue: Double?
        var timezone: String?

        enum CodingKeys: String, CodingKey {
            case themeColor = "theme_color"
            case fontFamily = "font_family"
            case customAccentHue = "custom_accent_hue"
            case timezone
        }

        init(from decoder: any Decoder) throws {
            let values = try decoder.container(keyedBy: CodingKeys.self)
            themeColor = try? values.decodeIfPresent(String.self, forKey: .themeColor)
            fontFamily = try? values.decodeIfPresent(String.self, forKey: .fontFamily)
            customAccentHue = try? values.decodeIfPresent(Double.self, forKey: .customAccentHue)
            timezone = try? values.decodeIfPresent(String.self, forKey: .timezone)
        }
    }
}
