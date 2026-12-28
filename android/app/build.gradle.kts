import java.time.Duration

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

android {
    namespace = "app.kizuna"
    compileSdk = 36

    defaultConfig {
        applicationId = "app.kizuna"
        minSdk = 26
        targetSdk = 36
        versionCode = 1
        versionName = "0.1.0"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }
    androidResources { localeFilters += listOf("en", "fr") }
    buildFeatures {
        compose = true
        buildConfig = true
    }
    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
            // 10.0.2.2 désigne la machine hôte vue depuis l'émulateur.
            buildConfigField("String", "API_URL", "\"${providers.gradleProperty("kizuna.apiUrl").getOrElse("http://10.0.2.2:8080")}\"")
        }
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            // Volontairement inutilisable tant que l'adresse de production n'est pas fournie : -Pkizuna.apiUrl=https://…
            buildConfigField("String", "API_URL", "\"${providers.gradleProperty("kizuna.apiUrl").getOrElse("https://api.kizuna.invalid")}\"")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    testOptions { unitTests.isIncludeAndroidResources = true }
    lint {
        warningsAsErrors = false
        abortOnError = true
        // Les versions sont figées volontairement (voir documentation/adr/0004).
        disable += setOf("GradleDependency", "NewerVersionAvailable", "AndroidGradlePluginVersion", "OldTargetApi")
    }
}

dependencies {
    implementation(project(":core:data"))
    implementation(project(":core:network"))
    implementation(project(":core:ui"))
    implementation(project(":feature:auth"))
    implementation(project(":feature:home"))
    implementation(project(":feature:quiz"))
    implementation(project(":feature:battles"))
    implementation(project(":feature:rankings"))
    implementation(project(":feature:profile"))
    implementation(libs.activity.compose)
    implementation(libs.navigation)
    implementation(libs.splash)
    implementation(libs.coroutines.android)
    testImplementation(platform(libs.compose.bom))
    testImplementation(libs.compose.test)
    testImplementation(libs.robolectric)
    testImplementation(libs.coroutines.test)
    androidTestImplementation(platform(libs.compose.bom))
    androidTestImplementation(libs.compose.test)
    androidTestImplementation(libs.androidx.junit)
    androidTestImplementation(libs.androidx.runner)
    debugImplementation(libs.compose.test.manifest)
}

tasks.withType<Test>().configureEach {
    maxHeapSize = "1500m"
    timeout = Duration.ofMinutes(5)
    // Les écrans rendus par ScreensTest, à relire après un changement visuel.
    systemProperty("kizuna.shots", layout.buildDirectory.dir("screens").get().asFile.path)
}
