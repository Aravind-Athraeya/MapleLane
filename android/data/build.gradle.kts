// Also a plain Kotlin library: concrete implementations of the ports the
// domain declares. Swapping these for a database or a server client is a
// change here and in the composition root, nowhere else.
//
// v0.3.0 is that swap: the in-memory stores became HTTP clients for the Go
// service, and :domain did not change a signature to allow it.
plugins {
    id("org.jetbrains.kotlin.jvm")
    id("org.jetbrains.kotlin.plugin.serialization")
}

kotlin {
    jvmToolchain(11)
}

dependencies {
    api(project(":domain"))
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.6.4")

    // 1.5.1 is the last line that pairs with Kotlin 1.8.22. HTTP itself goes
    // through java.net.HttpURLConnection rather than OkHttp: the client makes
    // five kinds of request, and a dependency that large should earn its place.
    // `api`, not `implementation`: ApiClient.decode is inline/reified, so its
    // Json instance is part of this module's public surface.
    api("org.jetbrains.kotlinx:kotlinx-serialization-json:1.5.1")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.jetbrains.kotlin:kotlin-test")
    testImplementation("org.jetbrains.kotlin:kotlin-test-junit")
    testImplementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.6.4")
}
