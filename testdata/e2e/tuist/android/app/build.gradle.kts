plugins {
    alias(libs.plugins.android.application)
}

// tie: the version comes from version.properties, which tie versions writes.
val tieVersion = file("version.properties").readLines()
    .filter { "=" in it && !it.startsWith("#") }
    .associate { it.substringBefore("=").trim() to it.substringAfter("=").trim() }

android {
    namespace = "com.example.notes"
    compileSdk = 36

    defaultConfig {
        applicationId = "com.example.notes"
        minSdk = 24
        targetSdk = 36
        versionName = tieVersion.getValue("versionName")
        versionCode = (findProperty("tie.versionCode") as String?)?.toInt()
            ?: tieVersion.getValue("versionCode").toInt()
    }

    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
        }
        release {
            isMinifyEnabled = false
        }
    }
}
