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
    public let font: FontDefinition
    public let touchTarget: Double

    public subscript(role: ColorRole) -> ScreenColor {
        colors[role] ?? ScreenColor(space: .sRGB, red: 1, green: 0, blue: 1)
    }

    public func highlight(_ size: ShadowHighlightSize) -> ScreenColor {
        highlights[size] ?? ScreenColor(space: .sRGB, red: 1, green: 1, blue: 1, opacity: 0.2)
    }

    /// The stylesheet's neutral grays, `--clr-gray-*` in `_colors.scss`, which no theme changes.
    public enum Gray: Double, Sendable {
        case g400 = 0.47
        case g500 = 0.40
        case g600 = 0.33

        public var color: ScreenColor {
            ScreenColor(space: .sRGB, red: rawValue, green: rawValue, blue: rawValue)
        }
    }

    /// The `--clr-black-trans-*` shadows the raised and sunken surfaces cast.
    public static func shade(_ opacity: Double) -> ScreenColor {
        ScreenColor(space: .sRGB, red: 0.05, green: 0.05, blue: 0.05, opacity: opacity)
    }
}

extension ThemeCatalog {
    /// The look the preferences name, resolved as the web app's useTheme resolves it.
    ///
    /// An unknown theme or font falls back to the default, as the API's own defaults do. Random picks one of the
    /// other themes, and `pick` chooses it, so a test can fix the choice. A custom accent hue applies to a hue theme
    /// alone, because a named theme fixes its accent.
    public func look(
        for preferences: LookPreferences,
        pick: ([ThemeDefinition]) -> ThemeDefinition? = { $0.randomElement() }
    ) -> Look {
        var theme = preferences.themeID.flatMap(theme(id:)) ?? theme(id: defaultThemeID)
        if case .random = theme?.kind {
            theme = pick(themes.filter { if case .random = $0.kind { false } else { true } })
        }
        var baseHue = defaultThemeHue
        var accentHue = defaultAccentHue
        var fixed: [ColorRole: String] = [:]
        switch theme?.kind {
        case .hue(let hue):
            baseHue = hue
            accentHue = preferences.accentHue ?? defaultAccentHue
        case .named(let colors):
            fixed = colors
        case .random, nil:
            break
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
            font: font,
            touchTarget: touchTarget
        )
    }
}
