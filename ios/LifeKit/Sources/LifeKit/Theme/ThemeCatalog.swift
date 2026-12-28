import Foundation

/// A color the web app's stylesheet names, by its key in themes.json.
public enum ColorRole: String, Sendable, Hashable, CaseIterable {
    case primaryDarker, primary, primaryLighter
    case accent, accentLight, accentDark
    case secondary, tertiary, info, subtle
    case text, error, warning, success, overdue
}

/// Which of the two hues a role's formula turns from.
public enum HueSource: Sendable, Hashable {
    /// The color theme's own hue.
    case base
    /// The person's accent hue.
    case accent
}

/// A color in OKLCH, as CSS writes `oklch(L C H)`.
public struct OKLCH: Sendable, Hashable {
    public let lightness: Double
    public let chroma: Double
    public let hue: Double

    public init(lightness: Double, chroma: Double, hue: Double) {
        self.lightness = lightness
        self.chroma = chroma
        self.hue = hue
    }
}

/// How a role's color follows the theme's hue: `oklch(lightness chroma (hue + hueTurn) % 360)`.
public struct RoleFormula: Sendable, Hashable {
    public let lightness: Double
    public let chroma: Double
    public let hueSource: HueSource
    public let hueTurn: Double
}

/// A shadow tint, `--clr-black-trans-<step>`: a near-black at the shade's lightness, at the step's opacity.
public struct Shade: Sendable, Hashable {
    public let lightness: Double
    public let alpha: Double
}

/// The highlight sizes the neumorphic shadows take, from the stylesheet's `--clr-shadow-highlight-*`.
public enum ShadowHighlightSize: String, Sendable, Hashable {
    case small, medium, large
}

/// A shadow highlight, derived from a role so it never reads as the surface's complement.
public struct ShadowHighlight: Sendable, Hashable {
    public let fromRole: ColorRole
    public let lightnessAdded: Double
    public let chromaScale: Double
    public let alpha: Double
}

/// One theme the person may pick, as the web app's theme picker lists it.
public struct ThemeDefinition: Sendable, Hashable, Identifiable {
    public enum Kind: Sendable, Hashable {
        /// Every formula role turns from this hue.
        case hue(Double)
        /// Each listed role takes a fixed `#rrggbb`, and the rest keep their formula or fixed color.
        case named([ColorRole: String])
        /// Each open picks another theme at random.
        case random
    }

    public let id: String
    public let name: String
    public let kind: Kind
    /// Whether the person's custom accent hue applies while this theme is their preference. It is themes.json's
    /// `type: color`, which the web app's accent watch reads, so Random takes the custom hue whatever it picks.
    public let takesAccentHue: Bool
}

/// One weight of a font, by the file the app bundles from `web/public/fonts/`.
public struct FontFile: Sendable, Hashable {
    public let weight: Int
    public let phoneFile: String
}

/// A font the person may pick.
public struct FontDefinition: Sendable, Hashable, Identifiable {
    public let id: String
    public let name: String
    /// The family name the font's own files declare.
    public let family: String
    public let monospaced: Bool
    public let files: [FontFile]
}

/// Everything themes.json defines. `ThemeCatalog.webApp` is the one the build writes from the web app's file.
public struct ThemeCatalog: Sendable {
    public let defaultThemeID: String
    public let defaultAccentHue: Double
    public let defaultFontID: String
    /// The smallest side of anything a finger taps, in points.
    public let touchTarget: Double
    public let formulas: [ColorRole: RoleFormula]
    public let fixedColors: [ColorRole: OKLCH]
    /// The neutral grays, `--clr-gray-<step>`, by step, as the lightness of an sRGB gray from 0 to 1.
    public let grays: [Int: Double]
    /// The shadow tints the raised and sunken surfaces cast, by step.
    public let shades: [Int: Shade]
    public let shadowHighlights: [ShadowHighlightSize: ShadowHighlight]
    public let themes: [ThemeDefinition]
    public let fonts: [FontDefinition]

    public func theme(id: String) -> ThemeDefinition? {
        themes.first { $0.id == id }
    }

    public func font(id: String) -> FontDefinition? {
        fonts.first { $0.id == id }
    }

    /// The base hue of the default theme, which a theme with no hue of its own falls back to.
    var defaultThemeHue: Double {
        if case .hue(let hue) = theme(id: defaultThemeID)?.kind {
            return hue
        }
        return 0
    }
}
