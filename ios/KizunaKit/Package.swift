// swift-tools-version: 6.0
import PackageDescription

let features = ["Authentication", "Home", "Quiz", "Battles", "Rankings", "Profile"]

let package = Package(
    name: "KizunaKit",
    defaultLocalization: "en",
    platforms: [.iOS(.v17)],
    products: [.library(name: "KizunaKit", targets: ["Core", "Networking", "DesignSystem"] + features)],
    targets: [
        .target(name: "Core"),
        .target(name: "Networking", dependencies: ["Core"]),
        .target(name: "DesignSystem", dependencies: ["Core"], resources: [.process("Resources")]),
    ] + features.map { .target(name: $0, dependencies: ["Core", "DesignSystem"]) } + [
        .testTarget(name: "NetworkingTests", dependencies: ["Networking"]),
        .testTarget(name: "FeatureTests", dependencies: ["Quiz", "Battles", "DesignSystem"]),
    ],
    swiftLanguageModes: [.v5]
)
