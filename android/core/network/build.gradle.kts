plugins {
    `java-library`
    alias(libs.plugins.kotlin.jvm)
    alias(libs.plugins.kotlin.serialization)
}

dependencies {
    api(project(":core:domain"))
    implementation(libs.ktor.core)
    implementation(libs.ktor.okhttp)
    implementation(libs.ktor.websockets)
    implementation(libs.ktor.negotiation)
    implementation(libs.ktor.json)
    testImplementation(libs.junit)
    testImplementation(libs.coroutines.test)
    testImplementation(libs.ktor.mock)
}

tasks.test {
    // LiveApiTest joue contre un vrai serveur quand cette variable est fournie, et se déclare ignoré sinon.
    inputs.property("api", providers.environmentVariable("KIZUNA_TEST_API").orElse(""))
    testLogging { events("passed", "skipped", "failed") }
}
