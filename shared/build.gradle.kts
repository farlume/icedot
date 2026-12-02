plugins {
    kotlin("multiplatform")
    kotlin("plugin.serialization")
    id("com.android.library")
}

kotlin {
    androidTarget()
    jvm()
    if (System.getProperty("os.name") == "Mac OS X") {
        iosArm64()
        iosSimulatorArm64()
    }
    jvmToolchain(17)
    sourceSets {
        commonMain.dependencies {
            api("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.10.2")
            api("org.jetbrains.kotlinx:kotlinx-serialization-json:1.9.0")
            api("io.ktor:ktor-client-core:3.3.3")
            implementation("io.ktor:ktor-client-content-negotiation:3.3.3")
            implementation("io.ktor:ktor-serialization-kotlinx-json:3.3.3")
        }
        androidMain.dependencies { implementation("io.ktor:ktor-client-okhttp:3.3.3") }
        jvmMain.dependencies { implementation("io.ktor:ktor-client-cio:3.3.3") }
        if (System.getProperty("os.name") == "Mac OS X") {
            iosMain.dependencies { implementation("io.ktor:ktor-client-darwin:3.3.3") }
        }
        commonTest.dependencies {
            implementation(kotlin("test"))
            implementation("io.ktor:ktor-client-mock:3.3.3")
            implementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.10.2")
        }
    }
}

android {
    namespace = "dev.icedot.shared"
    compileSdk = 36
    defaultConfig {
        minSdk = 26
        val configuredServerUrl = (providers.environmentVariable("ICEDOT_SERVER_URL").orNull
            ?: providers.gradleProperty("icedot.serverUrl").orNull
            ?: "http://10.0.2.2:8081").trim()
        val escaped = configuredServerUrl.replace("\\", "\\\\").replace("\"", "\\\"")
        buildConfigField("String", "DEFAULT_SERVER_URL", "\"$escaped\"")
    }
    buildFeatures {
        buildConfig = true
    }
}
