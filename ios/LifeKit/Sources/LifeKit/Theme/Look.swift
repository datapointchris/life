import Foundation

/// The three preferences that choose the look, as the web app reads them from the person's preferences.
public struct LookPreferences: Sendable, Hashable, Codable {
    public var themeID: String?
    public var fontID: String?
    public var accentHue: Double?

    public init(themeID: String? = nil, fontID: String? = nil, accentHue: Double? = nil) {
        self.themeID = themeID
        self.fontID = fontID
        self.accentHue = accentHue
    }
}

/// Every color, the font and the touch target one screen draws with.
public struct Look: Sendable, Hashable {
    /// The theme drawn. Where the person picked Random, the theme the open picked.
    public let themeID: String
    public let colors: [ColorRole: ScreenColor]
    public let highlights: [ShadowHighlightSize: ScreenColor]
    public let grays: [Int: ScreenColor]
    public let shades: [Int: ScreenColor]
    public let font: FontDefinition
    public let touchTarget: Double

    public subscript(role: ColorRole) -> ScreenColor {
        colors[role] ?? ScreenColor(space: .sRGB, red: 1, green: 0, blue: 1)
    }

    public func highlight(_ size: ShadowHighlightSize) -> ScreenColor {
        highlights[size] ?? ScreenColor(space: .sRGB, red: 1, green: 1, blue: 1, opacity: 0.2)
    }

    /// The neutral gray `--clr-gray-<step>`, which no theme changes.
    public func gray(_ step: Int) -> ScreenColor {
        grays[step] ?? ScreenColor(space: .sRGB, red: 1, green: 0, blue: 1)
    }

    /// The shadow tint `--clr-black-trans-<step>`.
    public func shade(_ step: Int) -> ScreenColor {
        shades[step] ?? ScreenColor(space: .sRGB, red: 1, green: 0, blue: 1)
    }
}

extension ThemeCatalog {
    /// The look the preferences name, resolved as the web app's useTheme resolves it.
    ///
    /// An unknown theme or font falls back to the default, as the API's own defaults do. Random picks one of the
    /// other themes, and `pick` chooses it, so a test can fix the choice. A custom accent hue applies where the
    /// preferred theme takes one, as ``ThemeDefinition/takesAccentHue`` says, whatever Random picked.
    public func look(
        for preferences: LookPreferences,
        pick: ([ThemeDefinition]) -> ThemeDefinition? = { $0.randomElement() }
    ) -> Look {
        let preferred = preferences.themeID.flatMap(theme(id:)) ?? theme(id: defaultThemeID)
        var theme = preferred
        if case .random = preferred?.kind {
            theme = pick(themes.filter { if case .random = $0.kind { false } else { true } })
        }
        var baseHue = defaultThemeHue
        var accentHue = defaultAccentHue
        var fixed: [ColorRole: String] = [:]
        switch theme?.kind {
        case .hue(let hue):
            baseHue = hue
        case .named(let colors):
            fixed = colors
        case .random, nil:
            break
        }
        if preferred?.takesAccentHue == true, let custom = preferences.accentHue {
            accentHue = custom
        }

        var formulaColors: [ColorRole: OKLCH] = fixedColors
        for (role, formula) in formulas {
            let hue = (formula.hueSource == .base ? baseHue : accentHue) + formula.hueTurn
            formulaColors[role] = OKLCH(
                lightness: formula.lightness, chroma: formula.chroma, hue: hue.truncatingRemainder(dividingBy: 360))
        }
        var colors = formulaColors.mapValues { $0.displayP3() }
        for (role, hex) in fixed {
            if let color = ScreenColor(hex: hex) {
                colors[role] = color
                formulaColors[role] = OKLCH(sRGB: color)
            }
        }

        var highlights: [ShadowHighlightSize: ScreenColor] = [:]
        for (size, highlight) in shadowHighlights {
            guard let from = formulaColors[highlight.fromRole] else { continue }
            highlights[size] = OKLCH(
                lightness: from.lightness + highlight.lightnessAdded,
                chroma: from.chroma * highlight.chromaScale,
                hue: from.hue
            ).displayP3(opacity: highlight.alpha)
        }

        let font = preferences.fontID.flatMap(font(id:)) ?? font(id: defaultFontID) ?? fonts[0]
        return Look(
            themeID: theme?.id ?? defaultThemeID,
            colors: colors,
            highlights: highlights,
            grays: grays.mapValues { ScreenColor(space: .sRGB, red: $0, green: $0, blue: $0) },
            shades: shades.mapValues {
                ScreenColor(space: .sRGB, red: $0.lightness, green: $0.lightness, blue: $0.lightness, opacity: $0.alpha)
            },
            font: font,
            touchTarget: touchTarget
        )
    }
}
