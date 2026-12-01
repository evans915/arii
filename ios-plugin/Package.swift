// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "AriiNative",
    platforms: [.iOS(.v15)],
    products: [
        .library(name: "AriiNative", targets: ["AriiPlugin"])
    ],
    dependencies: [
        .package(url: "https://github.com/ionic-team/capacitor-swift-pm.git", from: "8.0.0")
    ],
    targets: [
        .binaryTarget(name: "Arii", path: "Arii.xcframework"),
        .target(
            name: "AriiPlugin",
            dependencies: [
                .product(name: "Capacitor", package: "capacitor-swift-pm"),
                .product(name: "Cordova", package: "capacitor-swift-pm"),
                "Arii",
            ],
            path: "Sources/AriiPlugin"
        ),
    ]
)
