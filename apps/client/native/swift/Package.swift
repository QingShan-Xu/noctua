// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "NoctuaNative",
    platforms: [.macOS(.v13), .iOS(.v16)],
    products: [.library(name: "NoctuaNative", type: .dynamic, targets: ["NoctuaNative"])],
    dependencies: [],
    targets: [
        .target(name: "NoctuaNative"),
    ],
    swiftLanguageModes: [.v5]
)
