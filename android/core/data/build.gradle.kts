plugins {
    alias(libs.plugins.android.library)
}

dependencies {
    api(project(":core:domain"))
    implementation(project(":core:network"))
    implementation(libs.datastore)
    implementation(libs.coroutines.android)
}
