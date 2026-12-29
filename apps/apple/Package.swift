// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Noctua",
    platforms: [.macOS(.v15), .iOS(.v18)],
    dependencies: [
        .package(url: "https://github.com/kubai087/kubai-icons-swift", from: "0.36.0")
    ],
    targets: [
        .executableTarget(
            name: "Noctua",
            dependencies: [
                .product(name: "KubaiIcons", package: "kubai-icons-swift")
            ],
            resources: [.copy("Books")]
        ),
        .testTarget(name: "NoctuaTests", dependencies: ["Noctua"])
    ]
)
