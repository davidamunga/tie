plugins {
    alias(libs.plugins.android.application)
}

android {
    namespace = "com.example.notes"
    compileSdk = 36

    defaultConfig {
        applicationId = "com.example.notes"
        minSdk = 26
        targetSdk = 36
        versionCode = 7
        versionName = "1.2.0"
    }

    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
        }
        create("internal") {
            initWith(getByName("release"))
            applicationIdSuffix = ".internal"
            matchingFallbacks += listOf("release")
        }
        release {
            isMinifyEnabled = false
        }
    }
}
