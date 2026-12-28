import Foundation

/// A run of an item's note: words as typed, or a link that opens on a tap.
public enum NotePart: Sendable, Hashable {
    case text(String)
    case link(String, URL)
}

/// The note split at each `http://` or `https://` address, so a row can open the address.
///
/// A sentence's closing punctuation stays out of the link, so `see https://example.com.` opens the address.
public func noteParts(_ note: String) -> [NotePart] {
    var parts: [NotePart] = []
    var rest = note[...]
    while let match = rest.firstMatch(of: /https?:\/\/[^\s<>"]+/) {
        var address = match.output[...]
        while let last = address.last, ".,;:!?'".contains(last) || (last == ")" && !address.contains("(")) {
            address = address.dropLast()
        }
        let before = rest[..<match.range.lowerBound]
        if !before.isEmpty {
            parts.append(.text(String(before)))
        }
        if let url = URL(string: String(address)) {
            parts.append(.link(String(address), url))
        } else {
            parts.append(.text(String(address)))
        }
        rest = rest[address.endIndex...]
    }
    if !rest.isEmpty {
        parts.append(.text(String(rest)))
    }
    return parts
}
