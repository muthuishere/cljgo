// Compile-check module: proves the EMITTED Compose compiles against the same
// Store the control uses. Separate module so it never clobbers the control app.
// Sources are copied in by ../../verify.sh — this module is generated, not authored.
plugins {
    id("com.android.library")
    id("org.jetbrains.kotlin.plugin.compose")
}

// The skippability gate. Without this the strongest quality claim about the
// emitted Compose is a structural proxy (we grep for `key =`); with it the
// Compose compiler itself reports, per function, whether recomposition can be
// skipped. ../../verify.sh step 7 asserts on the file this writes.
composeCompiler {
    reportsDestination = layout.buildDirectory.dir("compose_reports")
    metricsDestination = layout.buildDirectory.dir("compose_metrics")
}

android {
    namespace = "dev.cljgo.s81"
    compileSdk = 36
    defaultConfig { minSdk = 26 }
    buildFeatures { compose = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation(platform("androidx.compose:compose-bom:2025.09.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
}
