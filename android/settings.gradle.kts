pluginManagement {
    repositories { google(); mavenCentral(); gradlePluginPortal() }
}
dependencyResolutionManagement {
    repositoriesMode = RepositoriesMode.FAIL_ON_PROJECT_REPOS
    repositories { google(); mavenCentral() }
}
rootProject.name = "kizuna"
include(":app", ":core:domain", ":core:network", ":core:data", ":core:ui")
include(":feature:auth", ":feature:home", ":feature:quiz", ":feature:battles", ":feature:rankings", ":feature:profile")
