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
        versionCode = 3
        versionName = "0.3.0"
    }
}
