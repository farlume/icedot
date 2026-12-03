plugins {
    id("com.android.application")
    kotlin("multiplatform")
    kotlin("plugin.compose")
}

kotlin {
    androidTarget()
    jvmToolchain(17)
    sourceSets.androidMain.dependencies {
        implementation(project(":composeApp"))
        implementation(project(":shared"))
        implementation("androidx.activity:activity-compose:1.11.0")
        implementation("androidx.work:work-runtime-ktx:2.10.5")
        implementation("androidx.core:core-ktx:1.17.0")
    }
}

android {
    namespace = "dev.icedot.android"
    compileSdk = 36
    defaultConfig {
        applicationId = "dev.icedot.remote"
        minSdk = 26
        targetSdk = 36
        versionCode = 5
        versionName = "0.4.1"
    }

    val keystorePath = System.getenv("ANDROID_KEYSTORE_PATH")
    val keystorePassword = System.getenv("ANDROID_KEYSTORE_PASSWORD")
    val keyAliasName = System.getenv("ANDROID_KEY_ALIAS")
    val keyPasswordValue = System.getenv("ANDROID_KEY_PASSWORD")

    if (!keystorePath.isNullOrBlank() && !keystorePassword.isNullOrBlank() && !keyAliasName.isNullOrBlank()) {
        signingConfigs {
            create("release") {
                storeFile = file(keystorePath)
                storePassword = keystorePassword
                keyAlias = keyAliasName
                keyPassword = keyPasswordValue ?: keystorePassword
            }
        }
        buildTypes {
            getByName("release") {
                signingConfig = signingConfigs.getByName("release")
            }
        }
    }
}
