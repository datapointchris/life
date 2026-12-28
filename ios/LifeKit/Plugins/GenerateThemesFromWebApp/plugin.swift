// Runs themes-json-to-swift on the target's themes.json, a link to the web app's file, so the app's look is
// written from that file at every build that finds it changed.

import Foundation
import PackagePlugin

@main
struct GenerateThemesFromWebApp: BuildToolPlugin {
    func createBuildCommands(context: PluginContext, target: Target) throws -> [Command] {
        guard let target = target as? SourceModuleTarget,
            let themes = target.sourceFiles.first(where: { $0.url.lastPathComponent == "themes.json" })
        else {
            return []
        }
        let output = context.pluginWorkDirectoryURL.appending(path: "ThemeCatalog+WebApp.swift")
        return [
            .buildCommand(
                displayName: "Write the web app's themes.json as Swift",
                executable: try context.tool(named: "themes-json-to-swift").url,
                arguments: [themes.url.path(), output.path()],
                inputFiles: [themes.url],
                outputFiles: [output]
            )
        ]
    }
}
