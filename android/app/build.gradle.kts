import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

/**
 * The Google Maps key, read from local.properties — which is gitignored.
 *
 * Never committed, never in a build file, and absent on a fresh clone:
 * the build works without it and the app falls back to a renderer that
 * needs no key. A key in a repository is a key on somebody's bill the
 * first time the repository is cloned.
 *
 * Set it as `MAPS_API_KEY=AIza...` in android/local.properties, or export
 * MAPLELANE_ANDROID_MAPS_KEY for CI.
 */
val mapsApiKey: String = Properties().run {
    val file = rootProject.file("local.properties")
    if (file.exists()) file.inputStream().use { load(it) }
    getProperty("MAPS_API_KEY")
        ?: System.getenv("MAPLELANE_ANDROID_MAPS_KEY")
        ?: ""
}

android {
    namespace = "ca.maplelane.app"
    compileSdk = 33

    defaultConfig {
        applicationId = "ca.maplelane.app"
        minSdk = 24
        targetSdk = 33
        versionCode = 1
        versionName = "0.4.0"

        // The Maps SDK reads this from the manifest. Empty is a valid state:
        // the map renders grey and the app says the key is missing rather
        // than failing to build.
        manifestPlaceholders["mapsApiKey"] = mapsApiKey
    }

    buildTypes {
        release {
            isMinifyEnabled = false
        }
    }

    buildFeatures {
        compose = true
    }

    composeOptions {
        // Must match the Kotlin version: 1.4.8 pairs with Kotlin 1.8.22.
        kotlinCompilerExtensionVersion = "1.4.8"
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_11
        targetCompatibility = JavaVersion.VERSION_11
    }

    kotlinOptions {
        jvmTarget = "11"
    }

    packagingOptions {
        resources.excludes += "/META-INF/{AL2.0,LGPL2.1}"
    }

    sourceSets["main"].java.srcDirs("src/main/kotlin")
    sourceSets["test"].java.srcDirs("src/test/kotlin")

    testOptions {
        unitTests {
            // ProfileState is plain Kotlin over Compose's snapshot system, so
            // it runs on the JVM. The default stubs keep any stray framework
            // call from throwing instead of failing the assertion that matters.
            isReturnDefaultValues = true
        }
    }
}

dependencies {
    implementation(project(":domain"))
    implementation(project(":data"))

    implementation(platform("androidx.compose:compose-bom:2023.06.01"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.activity:activity-compose:1.7.2")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.6.1")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.6.1")
    implementation("androidx.navigation:navigation-compose:2.6.0")
    implementation("androidx.core:core-ktx:1.10.1")

    // EncryptedSharedPreferences, for the refresh token. Plain
    // SharedPreferences is a plain-text XML file that a rooted device or an
    // `adb backup` reads straight off, and a thirty-day credential for
    // somebody's account does not belong in one.
    //
    // alpha06 is the newest release this toolchain can take, and that was
    // checked rather than assumed: both 1.1.0-alpha07 and 1.1.0 fail this build
    // with "requires Android Gradle plugin 8.1.1 or higher" and want compileSdk
    // 34, which AGP 7.4.2 does not support. The only alternative is 1.0.0,
    // whose Tink is three years older. So: an alpha, knowingly, until this
    // project moves to AGP 8 — at which point 1.1.0 stable is a one-line change.
    implementation("androidx.security:security-crypto:1.1.0-alpha06")

    // Google Maps. 18.2.0 and maps-compose 2.11.4 are the last pair that
    // tracks Kotlin 1.8.22 and Compose 1.4.8; newer maps-compose wants a
    // newer Compose compiler than this build uses.
    implementation("com.google.android.gms:play-services-maps:18.2.0")
    implementation("com.google.maps.android:maps-compose:2.11.4")

    debugImplementation("androidx.compose.ui:ui-tooling")
    implementation("androidx.compose.ui:ui-tooling-preview")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.jetbrains.kotlin:kotlin-test")
    testImplementation("org.jetbrains.kotlin:kotlin-test-junit")
    testImplementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.6.4")
}
