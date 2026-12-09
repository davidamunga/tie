import ProjectDescription

let project = Project(
    name: "Notes",
    targets: [
        .target(
            name: "Notes",
            destinations: .iOS,
            product: .app,
            bundleId: "com.example.notes",
            deploymentTargets: .iOS("17.0"),
            infoPlist: .extendingDefault(with: [
                "UILaunchScreen": [:],
                "CFBundleShortVersionString": "$(MARKETING_VERSION)",
                "CFBundleVersion": "$(CURRENT_PROJECT_VERSION)",
            ]),
            sources: ["Notes/**/*.swift"],
            resources: ["Notes/Resources/**"],
            settings: .settings(configurations: [
                .debug(name: "Debug", xcconfig: "Notes/Version.xcconfig"),
                .release(name: "Release", xcconfig: "Notes/Version.xcconfig"),
            ])
        ),
    ]
)
