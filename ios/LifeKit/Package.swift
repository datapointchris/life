// swift-tools-version: 6.0

// What the life app shows and does, apart from its SwiftUI screens: the client generated from life's
// openapi.json, the look generated from the web app's themes.json, and the view models each screen drives.
// It builds and tests on Linux, so a desk without Xcode checks everything here but the screens.
// swiftappkit holds what life's app shares with the other phone apps: the client's generation and setup, failed-call
// text, the sign-in state, kept reads and the undo window.

import PackageDescription

let package = Package(
    name: "LifeKit",
    platforms: [.iOS(.v18), .macOS(.v15)],
    products: [
        .library(name: "LifeKit", targets: ["LifeKit", "LifeAPI"])
    ],
    // Every pin is exact, because the app's generated project carries no Package.resolved and Xcode reads none of a
    // local package's. So these requirements hold the app build at the releases the tests here run. swiftappkit pins
    // swift-openapi-generator exactly itself.
    dependencies: [
        .package(url: "https://github.com/apple/swift-http-types", exact: "1.9.0"),
        .package(url: "https://github.com/apple/swift-openapi-runtime", exact: "1.13.4"),
        .package(url: "https://github.com/apple/swift-openapi-urlsession", exact: "1.4.0"),
        .package(url: "https://github.com/datapointchris/swiftapplogin", exact: "0.1.0"),
        // project.yml names the same revision, because the app target imports SwiftAppKit too.
        .package(url: "https://github.com/datapointchris/swiftappkit", revision: "cc115a90072089981f565d9fb1db85dc5082050a"),
    ],
    targets: [
        // The client generates from openapi.json, a link to the one at the repo's root, and the config beside it.
        .target(
            name: "LifeAPI",
            dependencies: [
                .product(name: "OpenAPIRuntime", package: "swift-openapi-runtime"),
                .product(name: "SwiftAppKit", package: "swiftappkit"),
            ],
            plugins: [.plugin(name: "GenerateClientFromOpenAPI", package: "swiftappkit")]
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
                .product(name: "OpenAPIRuntime", package: "swift-openapi-runtime"),
                // Linked only so the transport's pin above reaches the app build.
                .product(name: "OpenAPIURLSession", package: "swift-openapi-urlsession"),
                .product(name: "AppLogin", package: "swiftapplogin"),
                .product(name: "SwiftAppKit", package: "swiftappkit"),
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
                .product(name: "SwiftAppKit", package: "swiftappkit"),
            ]
        ),
    ]
)
