pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        mavenCentral()
    }
}

rootProject.name = "MapleLane"

// Three modules rather than one, so the dependency rule is enforced by the
// compiler instead of by convention: :domain is a plain Kotlin library that
// cannot see Android or Compose even if someone tries.
include(":domain", ":data", ":app")
