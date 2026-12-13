// Versions pinned to what a JDK 11 toolchain supports. AGP 8 would need
// JDK 17, which this machine does not have.
plugins {
    id("com.android.application") version "7.4.2" apply false
    id("org.jetbrains.kotlin.android") version "1.8.22" apply false
    id("org.jetbrains.kotlin.jvm") version "1.8.22" apply false
    // Must match the Kotlin version exactly, like the Compose compiler does.
    id("org.jetbrains.kotlin.plugin.serialization") version "1.8.22" apply false
}
