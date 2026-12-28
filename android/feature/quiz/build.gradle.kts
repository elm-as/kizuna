plugins {
    alias(libs.plugins.android.library)
    alias(libs.plugins.kotlin.compose)
}

android {
    buildFeatures { compose = true }
}

dependencies {
    implementation(project(":core:ui"))
    implementation(libs.activity.compose)
    testImplementation(libs.junit)
    testImplementation(libs.coroutines.test)
}
