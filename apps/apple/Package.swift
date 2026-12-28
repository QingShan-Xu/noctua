// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Noctua",
    platforms: [.macOS(.v15), .iOS(.v18)],
    targets: [
        .executableTarget(name: "Noctua", resources: [.copy("Books")]),
        .testTarget(name: "NoctuaTests", dependencies: ["Noctua"])
    ]
)
