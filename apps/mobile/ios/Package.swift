// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "GeoSentinelAgent",
    platforms: [
        .iOS(.v17),
    ],
    products: [
        .library(name: "GeoSentinelAgent", targets: ["GeoSentinelAgent"]),
    ],
    targets: [
        .target(
            name: "GeoSentinelAgent",
            path: "GeoSentinelAgent",
            exclude: [
                "Resources/Info.plist",
                "Resources/PrivacyInfo.xcprivacy",
                "Resources/BACKGROUND_LOCATION.md",
            ],
            resources: [
                .process("Resources/Assets.xcassets"),
            ]
        ),
        .testTarget(
            name: "GeoSentinelAgentTests",
            dependencies: ["GeoSentinelAgent"],
            path: "Tests/GeoSentinelAgentTests"
        ),
    ]
)
