// Generates life's client from the target's openapi.json, a link to the one life's API writes, through
// swift-openapi-generator's own command line tool.
//
// The generator's OpenAPIGenerator plugin reads the document as it stands, and drops every field the API writes
// as `T | None`. So this plugin first runs openapi-null-unions-to-optionals, and generates from what it writes.
// The arguments and the output files are the ones that plugin uses, at the generator release Package.swift pins.

import Foundation
import PackagePlugin

@main
struct GenerateClientFromLifeOpenAPI: BuildToolPlugin {
    /// Every file the generator writes, used or not, as its `OutputFileName` lists them.
    static let generatedFiles = [
        "Types.swift", "Types+Components.swift", "Types+Operations.swift", "Types+Components+Schemas.swift",
        "Types+Components+Parameters.swift", "Types+Components+RequestBodies.swift",
        "Types+Components+Responses.swift", "Types+Components+Headers.swift", "Client.swift", "Server.swift",
    ]

    func createBuildCommands(context: PluginContext, target: Target) throws -> [Command] {
        guard let target = target as? SourceModuleTarget else {
            return []
        }
        func file(named name: String) throws -> URL {
            guard let file = target.sourceFiles.first(where: { $0.url.lastPathComponent == name }) else {
                throw PluginFailure(description: "\(target.name) holds no \(name)")
            }
            return file.url
        }
        let document = try file(named: "openapi.json")
        let config = try file(named: "openapi-generator-config.yaml")
        let normalized = context.pluginWorkDirectoryURL.appending(path: "openapi.json")
        let sources = context.pluginWorkDirectoryURL.appending(path: "GeneratedSources")
        return [
            .buildCommand(
                displayName: "Rewrite life's null unions as optionals",
                executable: try context.tool(named: "openapi-null-unions-to-optionals").url,
                arguments: [document.path(), normalized.path()],
                inputFiles: [document],
                outputFiles: [normalized]
            ),
            .buildCommand(
                displayName: "Generate life's client",
                executable: try context.tool(named: "swift-openapi-generator").url,
                arguments: [
                    "generate", normalized.path(), "--config", config.path(), "--output-directory", sources.path(),
                    "--plugin-source", "build",
                ],
                inputFiles: [normalized, config],
                outputFiles: Self.generatedFiles.map { sources.appending(path: $0) }
            ),
        ]
    }
}

struct PluginFailure: Error, CustomStringConvertible {
    let description: String
}
