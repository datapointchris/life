// swift-tools-version: 6.0

// What the life app shows and does, apart from its SwiftUI screens: the client generated from life's
// openapi.json, the look generated from the web app's themes.json, and the view models each screen drives.
// It builds and tests on Linux, so a desk without Xcode checks everything here but the screens.

import PackageDescription

let package = Package(
    name: "LifeKit",
    platforms: [.iOS(.v18), .macOS(.v15)],
    products: [
        .library(name: "LifeKit", targets: ["LifeKit", "LifeAPI"])
    ],
    dependencies: [
        .package(url: "https://github.com/apple/swift-http-types", exact: "1.9.0"),
        .package(url: "https://github.com/apple/swift-openapi-generator", exact: "1.14.4"),
        .package(url: "https://github.com/apple/swift-openapi-runtime", exact: "1.13.4"),
        .package(url: "https://github.com/apple/swift-openapi-urlsession", exact: "1.4.0"),
        .package(url: "https://github.com/datapointchris/swiftapplogin", exact: "0.1.0"),
    ],
    targets: [
        // The client generates from openapi.json, a link to the one at the repo's root, and the config beside it.
        .target(
            name: "LifeAPI",
            dependencies: [
                .product(name: "OpenAPIRuntime", package: "swift-openapi-runtime")
            ],
            plugins: ["GenerateClientFromLifeOpenAPI"]
        ),
        .executableTarget(name: "openapi-null-unions-to-optionals"),
        .plugin(
            name: "GenerateClientFromLifeOpenAPI",
            capability: .buildTool(),
            dependencies: [
                "openapi-null-unions-to-optionals",
                .product(name: "swift-openapi-generator", package: "swift-openapi-generator"),
            ]
        ),
        .executableTarget(name: "themes-json-to-swift"),
        .plugin(
            name: "GenerateThemesFromWebApp",
            capability: .buildTool(),
            dependencies: ["themes-json-to-swift"]
        ),
        .target(
            name: "LifeKit",
            dependencies: [
                "LifeAPI",
                .product(name: "HTTPTypes", package: "swift-http-types"),
                .product(name: "OpenAPIRuntime", package: "swift-openapi-runtime"),
                .product(name: "OpenAPIURLSession", package: "swift-openapi-urlsession"),
                .product(name: "AppLogin", package: "swiftapplogin"),
            ],
            plugins: ["GenerateThemesFromWebApp"]
        ),
        .testTarget(
            name: "LifeKitTests",
            dependencies: [
                "LifeKit",
                "LifeAPI",
                .product(name: "HTTPTypes", package: "swift-http-types"),
                .product(name: "OpenAPIRuntime", package: "swift-openapi-runtime"),
            ]
        ),
    ]
)
