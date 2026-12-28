// Rewrites each `anyOf` or `oneOf` that admits `{"type": "null"}` as the optional of what else it admits, so
// swift-openapi-generator keeps the field.
//
// Usage: openapi-null-unions-to-optionals <openapi.json> <normalized openapi.json>
//
// FastAPI writes every `T | None` as `anyOf: [T, {"type": "null"}]`. The generator supports no null schema, and
// drops each such field from the type it generates, so `ShoppingItem` would have no `note` and no `section_id`.
// The rewrite keeps the union's other members and leaves the field out of its object's `required`. The generator
// then declares it optional, which decodes a null and an absent field alike. The API's own document is unchanged.

import Foundation

func isNull(_ schema: Any) -> Bool {
    (schema as? [String: Any])?["type"] as? String == "null"
}

func admitsNull(_ schema: Any) -> Bool {
    guard let object = schema as? [String: Any] else { return false }
    return ["anyOf", "oneOf"].contains { ((object[$0] as? [Any]) ?? []).contains(where: isNull) }
}

/// The schema, or any JSON below a document's root, with every null union in it rewritten.
func rewrite(_ value: Any) -> Any {
    if let list = value as? [Any] {
        return list.map(rewrite)
    }
    guard var object = value as? [String: Any] else {
        return value
    }
    // A property whose union admits null leaves `required`, read before the union is rewritten away.
    if let properties = object["properties"] as? [String: Any], let required = object["required"] as? [String] {
        let nullable = Set(properties.filter { admitsNull($0.value) }.keys)
        object["required"] = required.filter { !nullable.contains($0) }
    }
    for key in ["anyOf", "oneOf"] {
        guard let members = object[key] as? [Any], members.contains(where: isNull) else { continue }
        let kept = members.filter { !isNull($0) }
        object[key] = nil
        if kept.count == 1, let only = kept[0] as? [String: Any] {
            // The member's own keys describe the value. The union's keys, such as its title and description, stay.
            object.merge(only) { union, _ in union }
        } else if !kept.isEmpty {
            object[key] = kept
        }
    }
    return object.mapValues(rewrite)
}

let arguments = CommandLine.arguments
guard arguments.count == 3 else {
    FileHandle.standardError.write(Data("usage: openapi-null-unions-to-optionals <openapi.json> <output.json>\n".utf8))
    exit(2)
}
do {
    let document = try JSONSerialization.jsonObject(with: Data(contentsOf: URL(fileURLWithPath: arguments[1])))
    let normalized = try JSONSerialization.data(withJSONObject: rewrite(document), options: [.sortedKeys])
    try normalized.write(to: URL(fileURLWithPath: arguments[2]), options: .atomic)
} catch {
    FileHandle.standardError.write(Data("openapi-null-unions-to-optionals: \(error)\n".utf8))
    exit(1)
}
