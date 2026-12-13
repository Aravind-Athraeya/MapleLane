// A plain Kotlin library. No Android plugin, no Compose, nothing from the
// platform — which is the whole point. If a rule belongs to Maple Lane rather
// than to a screen, it lives here and is testable on the JVM in milliseconds.
plugins {
    id("org.jetbrains.kotlin.jvm")
}

kotlin {
    jvmToolchain(11)
    sourceSets.all { languageSettings.optIn("kotlin.RequiresOptIn") }
}

dependencies {
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.6.4")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.jetbrains.kotlin:kotlin-test")
    testImplementation("org.jetbrains.kotlin:kotlin-test-junit")
    testImplementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.6.4")
}
