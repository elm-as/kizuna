plugins {
    alias(libs.plugins.android.library)
    alias(libs.plugins.kotlin.compose)
}

android {
    buildFeatures { compose = true }
}

dependencies {
    api(project(":core:domain"))
    api(platform(libs.compose.bom))
    api(libs.compose.ui)
    api(libs.compose.material3)
    api(libs.compose.tooling.preview)
    api(libs.lifecycle.runtime)
    api(libs.lifecycle.viewmodel)
    implementation(libs.core.ktx)
    debugImplementation(libs.compose.tooling)
}
