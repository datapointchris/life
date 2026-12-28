import Foundation
import LifeKit
import SwiftAppKit
import Testing

@MainActor
struct AppearanceScenarios {
    let api = FakeLifeAPI()
    let lastReads = LastReads.scratch()

    @Test func theAppOpensInThePreferencesThemeAndFont() async {
        await api.set(preferences: ["theme_color": "green", "custom_accent_hue": 200, "font_family": "hack", "timezone": "America/Chicago"])
        let model = AppearanceModel(api: api, lastReads: lastReads)
        await model.read()
        #expect(model.failure == nil)
        #expect(model.look.themeID == "green")
        #expect(model.look[.primary] == OKLCH(lightness: 0.269, chroma: 0.05, hue: 155).displayP3())
        #expect(model.look[.accent] == OKLCH(lightness: 0.75, chroma: 0.157, hue: 200).displayP3())
        #expect(model.look.font.files.map(\.phoneFile) == ["Hack-Regular.ttf", "Hack-Bold.ttf"])
        #expect(model.calendar.zone.identifier == "America/Chicago")

        // The next open draws the same look before the API answers.
        await api.set(readsFailWith: 503)
        let nextOpen = AppearanceModel(api: api, lastReads: lastReads)
        #expect(nextOpen.look == model.look)
    }

    @Test func randomKeepsTheCustomAccentWhicheverThemeItPicks() {
        // The web app applies the accent while the preference is Random, so a named pick keeps it where it sets no color.
        let look = ThemeCatalog.webApp.look(for: LookPreferences(themeID: "random", accentHue: 200)) { themes in
            themes.first { $0.id == "nord" }
        }
        #expect(look.themeID == "nord")
        #expect(look[.accentDark] == OKLCH(lightness: 0.34, chroma: 0.076, hue: 200).displayP3())
    }

    @Test func aThemesPrimaryReadsBackAsTheWebSwatch() throws {
        // The web app draws the green theme's swatch, #0e2d1b, from primary's formula at hue 155.
        let swatch = OKLCH(sRGB: try #require(ScreenColor(hex: "#0e2d1b")))
        #expect(abs(swatch.lightness - 0.269) < 0.003)
        #expect(abs(swatch.chroma - 0.05) < 0.003)
        #expect(abs(swatch.hue - 155) < 2)
    }
}
