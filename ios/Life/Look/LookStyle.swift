import CoreText
import LifeKit
import SwiftUI

extension Color {
    init(_ color: ScreenColor) {
        switch color.space {
        case .sRGB:
            self.init(.sRGB, red: color.red, green: color.green, blue: color.blue, opacity: color.opacity)
        case .displayP3:
            self.init(.displayP3, red: color.red, green: color.green, blue: color.blue, opacity: color.opacity)
        }
    }
}

extension EnvironmentValues {
    @Entry var look: Look = ThemeCatalog.webApp.look(for: LookPreferences())
}

/// The web app's fonts, registered from the files the catalog names, by the PostScript name each file carries.
@MainActor
enum LookFonts {
    private static var postScriptNames: [String: [Int: String]] = [:]

    static func register(_ catalog: ThemeCatalog) {
        for font in catalog.fonts {
            for file in font.files {
                let parts = file.phoneFile.split(separator: ".", maxSplits: 1).map(String.init)
                guard parts.count == 2, let url = Bundle.main.url(forResource: parts[0], withExtension: parts[1]) else {
                    continue
                }
                _ = CTFontManagerRegisterFontsForURL(url as CFURL, .process, nil)
                let descriptors = CTFontManagerCreateFontDescriptorsFromURL(url as CFURL) as? [CTFontDescriptor] ?? []
                if let name = descriptors.first.flatMap({ CTFontDescriptorCopyAttribute($0, kCTFontNameAttribute) as? String }) {
                    postScriptNames[font.id, default: [:]][file.weight] = name
                }
            }
        }
    }

    static func name(of font: FontDefinition, weight: Int) -> String? {
        postScriptNames[font.id]?[weight] ?? postScriptNames[font.id]?[400]
    }
}

extension Look {
    /// The person's font at a size that grows with Dynamic Type, as the web's `--fs-*` scale grows with the page.
    @MainActor
    func text(_ size: CGFloat, bold: Bool = false, relativeTo style: Font.TextStyle = .body) -> Font {
        if let name = LookFonts.name(of: font, weight: bold ? 700 : 400) {
            return .custom(name, size: size, relativeTo: style)
        }
        return .system(size: size, weight: bold ? .bold : .regular, design: font.monospaced ? .monospaced : .default)
    }

    var isDark: Bool {
        let page = self[.primaryDarker]
        return (page.red + page.green + page.blue) / 3 < 0.5
    }
}

/// The type sizes the web pages use: `--fs-300` for rows, `--fs-400` for block titles, `--fs-500` for a screen's
/// title, and the small caps of a section's heading.
enum TypeSize {
    static let row: CGFloat = 16
    static let block: CGFloat = 19
    static let screen: CGFloat = 23
    static let heading: CGFloat = 13
}

/// The web's `--radius-*` steps that the phone's surfaces take.
enum Radius {
    static let small: CGFloat = 6
    static let card: CGFloat = 12
    static let pill: CGFloat = 20
}

/// `--shadow-card`: a surface raised off the page, lit from above and shaded below and to the right.
struct RaisedSurface: ViewModifier {
    @Environment(\.look) private var look
    var radius: CGFloat = Radius.card

    func body(content: Content) -> some View {
        content.background {
            RoundedRectangle(cornerRadius: radius)
                .fill(Color(look[.primary]))
                .shadow(color: Color(look.highlight(.medium)), radius: 1, x: 0, y: -2)
                .shadow(color: Color(look.shade(400)), radius: 2, x: 0, y: 4)
                .shadow(color: Color(look.shade(600)), radius: 8, x: 8, y: 8)
        }
    }
}

/// `--shadow-card-active`: a surface pressed into the page.
struct SunkenSurface: ViewModifier {
    @Environment(\.look) private var look
    var radius: CGFloat = Radius.card

    func body(content: Content) -> some View {
        content.background {
            RoundedRectangle(cornerRadius: radius)
                .fill(
                    Color(look[.primaryDarker])
                        .shadow(.inner(color: Color(look.shade(800)), radius: 3, x: 2, y: 2))
                        .shadow(.inner(color: Color(look.highlight(.small)), radius: 2, x: -1, y: -1))
                )
        }
    }
}

extension View {
    func raised(radius: CGFloat = Radius.card) -> some View { modifier(RaisedSurface(radius: radius)) }
    func sunken(radius: CGFloat = Radius.card) -> some View { modifier(SunkenSurface(radius: radius)) }
}
