plugins {
    // AGP 9 compiles Kotlin by itself; these two add Compose and kotlinx.serialization.
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

// The Android of the tests (sdk in src/test/resources/robolectric.properties), as the
// Robolectric version in libs.versions.toml names it.
val robolectricAndroid: Configuration by configurations.creating
val robolectricDir = layout.buildDirectory.dir("robolectric")
val robolectricJars by tasks.registering(Copy::class) {
    from(robolectricAndroid)
    into(robolectricDir)
}

// The release key (docs/android.md, "Releases"): the keystore file and its passwords, from the environment only.
val releaseKeystore: String? = providers.environmentVariable("ANDROID_KEYSTORE_FILE").orNull?.takeIf { it.isNotBlank() }
fun requiredEnv(name: String): String =
    providers.environmentVariable(name).orNull?.takeIf { it.isNotEmpty() }
        ?: throw GradleException("ANDROID_KEYSTORE_FILE is set, so $name must be set too")

android {
    namespace = "io.github.selfhostery.framepage"
    // Compose 1.13 needs the API of Android 17 QPR1 (37.1).
    compileSdk {
        version = release(37) { minorApiLevel = 1 }
    }

    defaultConfig {
        applicationId = "io.github.selfhostery.framepage"
        minSdk = 26
        targetSdk = 36
        // A release gets both from its tag (.github/workflows/android-release.yml):
        // -PversionName=1.2.3 -PversionCode=1002003.
        versionCode = providers.gradleProperty("versionCode").map(String::toInt).getOrElse(1)
        versionName = providers.gradleProperty("versionName").getOrElse("0.1.0")
    }

    // Debug builds are signed with android/debug.keystore, the same in every build (local, Docker, CI), so a new
    // debug APK installs over the previous one. Only the file is set: its alias and passwords are Android's standard
    // debug ones. It is not a secret and signs nothing but debug builds; releases get their own key (docs/android.md).
    signingConfigs {
        getByName("debug") {
            storeFile = rootProject.file("debug.keystore")
        }
        // The release key only when it is given in the environment (CI takes it from the repository's secrets);
        // without it the release APK is built unsigned (app-release-unsigned.apk).
        if (releaseKeystore != null) {
            create("release") {
                // PKCS12, whatever the file's name (.jks too); in PKCS12 the key's password is the keystore's,
                // so ANDROID_KEY_PASSWORD may be left out.
                storeFile = file(releaseKeystore)
                storeType = "PKCS12"
                storePassword = requiredEnv("ANDROID_KEYSTORE_PASSWORD")
                keyAlias = requiredEnv("ANDROID_KEY_ALIAS")
                keyPassword = providers.environmentVariable("ANDROID_KEY_PASSWORD").orNull?.takeIf { it.isNotEmpty() }
                    ?: storePassword
            }
        }
    }

    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
            versionNameSuffix = "-debug"
        }
        release {
            // No R8 for now: the tests run on the code as it is, not minified, and a class R8 removes or renames
            // by mistake (serialization, Retrofit, navigation routes) breaks only at run time, on a phone.
            isMinifyEnabled = false
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    // Only the two languages the app is translated into.
    androidResources {
        localeFilters += listOf("en", "ru", "de")
    }

    testOptions {
        unitTests {
            // Robolectric runs the Compose UI tests on the JVM with the app's resources.
            isIncludeAndroidResources = true
            all { test ->
                test.maxHeapSize = "3g"
                // Robolectric's Android jar comes through Gradle (its cache, its retries),
                // not through Robolectric's own download.
                test.dependsOn(robolectricJars)
                test.systemProperty("robolectric.offline", "true")
                test.systemProperty("robolectric.dependency.dir", robolectricDir.get().asFile.absolutePath)
            }
        }
    }

    lint {
        warningsAsErrors = false
        abortOnError = true
        checkDependencies = false
        // New library versions come through Dependabot and review, not through lint.
        disable += listOf("GradleDependency", "NewerVersionAvailable", "AndroidGradlePluginVersion")
    }
}

dependencies {
    robolectricAndroid(libs.robolectric.android)
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.appcompat)
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.browser)
    implementation(libs.androidx.datastore.preferences)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(libs.androidx.navigation.compose)
    implementation(platform(libs.compose.bom))
    implementation(libs.compose.ui)
    implementation(libs.compose.material3)
    implementation(libs.compose.material.icons)
    implementation(libs.compose.ui.tooling.preview)
    implementation(libs.coil.compose)
    implementation(libs.coil.network.okhttp)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.okhttp)
    implementation(libs.retrofit)
    implementation(libs.retrofit.kotlinx.serialization)
    debugImplementation(libs.compose.ui.tooling)
    debugImplementation(libs.compose.ui.test.manifest)

    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.coroutines.test)
    testImplementation(libs.okhttp.mockwebserver)
    testImplementation(libs.robolectric)
    testImplementation(libs.androidx.test.core)
    testImplementation(platform(libs.compose.bom))
    testImplementation(libs.compose.ui.test.junit4)
}
