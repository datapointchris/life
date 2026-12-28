// Writes the life web app's themes.json as Swift, so the app's look comes from the file that the web app's
// stylesheet and the API read too.
//
// Usage: themes-json-to-swift <themes.json> <ThemeCatalog+WebApp.swift>
//
// A key this tool does not know, a hue source other than base or accent, or a role that LifeKit's ColorRole
// does not name fails the build, so a change to the file is never dropped on the phone.

import Foundation

struct ThemesFile: Decodable {
    struct Role: Decodable {
        let lightness: Double
        let chroma: Double
        let hueSource: String
        let hueTurn: Double
    }

    struct FixedColor: Decodable {
        let lightness: Double
        let chroma: Double
        let hue: Double
    }

    struct Gray: Decodable {
        let lightness: Double
    }

    struct Shade: Decodable {
        let lightness: Double
        let alpha: Double
    }

    struct ShadowHighlight: Decodable {
        let fromRole: String
        let lightnessAdded: Double
        let chromaScale: Double
        let alpha: Double
    }

    struct Theme: Decodable {
        let id: String
        let name: String
        let type: String
        let hue: Double?
        let colors: [String: String]?
    }

    struct Font: Decodable {
        struct File: Decodable {
            let weight: Int
            let phoneFile: String
        }

        let id: String
        let name: String
        let family: String
        let category: String
        let files: [File]
    }

    let defaultTheme: String
    let defaultAccentHue: Double
    let defaultFont: String
    let roles: [String: Role]
    let fixedColors: [String: FixedColor]
    let grays: [String: Gray]
    let shades: [String: Shade]
    let shadowHighlights: [String: ShadowHighlight]
    let touchTargetPoints: Double
    let themes: [Theme]
    let fonts: [Font]
}

struct Refusal: Error, CustomStringConvertible {
    let description: String
}

func literal(_ text: String) -> String {
    var escaped = ""
    for scalar in text.unicodeScalars {
        switch scalar {
        case "\\": escaped += "\\\\"
        case "\"": escaped += "\\\""
        case "\n": escaped += "\\n"
        case _ where scalar.value < 0x20: escaped += "\\u{\(String(scalar.value, radix: 16))}"
        default: escaped.unicodeScalars.append(scalar)
        }
    }
    return "\"\(escaped)\""
}

func hueSource(_ word: String, role: String) throws -> String {
    switch word {
    case "base": return ".base"
    case "accent": return ".accent"
    default: throw Refusal(description: "themes.json gives role \(role) the hueSource \(literal(word)), where base or accent belongs")
    }
}

/// A gray's or a shade's step, as `--clr-gray-050` names it with `"050"`.
func step(_ key: String, of set: String) throws -> Int {
    guard let step = Int(key) else {
        throw Refusal(description: "themes.json's \(set) has the step \(literal(key)), where a number belongs")
    }
    return step
}

func swiftSource(of file: ThemesFile) throws -> String {
    var lines = [
        "// Written at build by themes-json-to-swift from web/src/composables/themes.json.",
        "",
        "extension ThemeCatalog {",
        "    /// The look that the web app's themes.json defines.",
        "    public static let webApp = ThemeCatalog(",
        "        defaultThemeID: \(literal(file.defaultTheme)),",
        "        defaultAccentHue: \(file.defaultAccentHue),",
        "        defaultFontID: \(literal(file.defaultFont)),",
        "        touchTarget: \(file.touchTargetPoints),",
        "        formulas: [",
    ]
    for (role, formula) in file.roles.sorted(by: { $0.key < $1.key }) {
        let source = try hueSource(formula.hueSource, role: role)
        lines.append(
            "            .\(role): RoleFormula(lightness: \(formula.lightness), chroma: \(formula.chroma), "
                + "hueSource: \(source), hueTurn: \(formula.hueTurn)),")
    }
    lines.append("        ],")
    lines.append("        fixedColors: [")
    for (role, color) in file.fixedColors.sorted(by: { $0.key < $1.key }) {
        lines.append("            .\(role): OKLCH(lightness: \(color.lightness), chroma: \(color.chroma), hue: \(color.hue)),")
    }
    lines.append("        ],")
    lines.append("        grays: [")
    for (step, gray) in try file.grays.map({ (try step($0.key, of: "grays"), $0.value) }).sorted(by: { $0.0 < $1.0 }) {
        lines.append("            \(step): \(gray.lightness / 100),")
    }
    lines.append("        ],")
    lines.append("        shades: [")
    for (step, shade) in try file.shades.map({ (try step($0.key, of: "shades"), $0.value) }).sorted(by: { $0.0 < $1.0 }) {
        lines.append("            \(step): Shade(lightness: \(shade.lightness / 100), alpha: \(shade.alpha)),")
    }
    lines.append("        ],")
    lines.append("        shadowHighlights: [")
    for (size, highlight) in file.shadowHighlights.sorted(by: { $0.key < $1.key }) {
        lines.append(
            "            .\(size): ShadowHighlight(fromRole: .\(highlight.fromRole), lightnessAdded: \(highlight.lightnessAdded), "
                + "chromaScale: \(highlight.chromaScale), alpha: \(highlight.alpha)),")
    }
    lines.append("        ],")
    lines.append("        themes: [")
    for theme in file.themes {
        let kind: String
        switch (theme.type, theme.hue, theme.colors) {
        case ("color", .some(let hue), nil):
            kind = ".hue(\(hue))"
        case ("color", nil, nil) where theme.id == "random":
            // The web app's useTheme.ts knows Random by this id, so the phone reads it the same way.
            kind = ".random"
        case ("color", nil, _):
            throw Refusal(description: "themes.json's color theme \(theme.id) has no hue, and only random may have none")
        case ("named", nil, .some(let colors)):
            let entries = colors.sorted(by: { $0.key < $1.key }).map { ".\($0.key): \(literal($0.value))" }
            kind = ".named([\(entries.joined(separator: ", "))])"
        default:
            throw Refusal(
                description: "themes.json's theme \(theme.id) is a \(literal(theme.type)) theme of a shape this tool does not read")
        }
        lines.append(
            "            ThemeDefinition(id: \(literal(theme.id)), name: \(literal(theme.name)), kind: \(kind), "
                + "takesAccentHue: \(theme.type == "color")),")
    }
    lines.append("        ],")
    lines.append("        fonts: [")
    for font in file.fonts {
        let files = font.files.map { "FontFile(weight: \($0.weight), phoneFile: \(literal($0.phoneFile)))" }
        lines.append(
            "            FontDefinition(id: \(literal(font.id)), name: \(literal(font.name)), family: \(literal(font.family)), "
                + "monospaced: \(font.category == "monospace"), files: [\(files.joined(separator: ", "))]),")
    }
    lines.append("        ]")
    lines.append("    )")
    lines.append("}")
    lines.append("")
    return lines.joined(separator: "\n")
}

let arguments = CommandLine.arguments
guard arguments.count == 3 else {
    FileHandle.standardError.write(Data("usage: themes-json-to-swift <themes.json> <output.swift>\n".utf8))
    exit(2)
}
do {
    let input = try Data(contentsOf: URL(fileURLWithPath: arguments[1]))
    let file = try JSONDecoder().decode(ThemesFile.self, from: input)
    try Data(swiftSource(of: file).utf8).write(to: URL(fileURLWithPath: arguments[2]), options: .atomic)
} catch {
    FileHandle.standardError.write(Data("themes-json-to-swift: \(error)\n".utf8))
    exit(1)
}
