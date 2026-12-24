plugins {
    id("com.android.application")
    id("com.github.triplet.play")
}

android {
    namespace = "com.cwhateverc.metahome"
    compileSdk = 36

    defaultConfig {
        applicationId = "com.cwhateverc.metahome"
        minSdk = 29
        targetSdk = 36
        manifestPlaceholders["mwdat_application_id"] =
            providers.environmentVariable("MWDAT_APPLICATION_ID").orElse("0").get()
        manifestPlaceholders["mwdat_client_token"] =
            providers.environmentVariable("MWDAT_CLIENT_TOKEN").orElse("0").get()
        versionCode = providers.environmentVariable("VERSION_CODE").map { raw ->
            raw.toIntOrNull() ?: error("VERSION_CODE must be an integer, was '$raw'")
        }.orElse(1).get()
        versionName = providers.environmentVariable("VERSION_NAME").orElse("0.1.0").get()
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    signingConfigs {
        create("release") {
            val keystorePath = System.getenv("KEYSTORE_PATH")
            if (!keystorePath.isNullOrBlank()) {
                storeFile = file(keystorePath)
            }
            storePassword = System.getenv("STORE_PASSWORD")
            keyAlias = System.getenv("KEY_ALIAS")?.takeIf { it.isNotBlank() } ?: "upload"
            keyPassword = System.getenv("KEY_PASSWORD")
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            signingConfig = signingConfigs.getByName("release")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        viewBinding = true
    }
}

// Credentials stay out of the repo. The pipeline sets PLAY_SERVICE_ACCOUNT_JSON
// to the secure-file path. The first Play app release is uploaded by hand from
// the meta-home-aab artifact; this task can fail until that release exists.
play {
    val credentialsPath = providers.environmentVariable("PLAY_SERVICE_ACCOUNT_JSON").orNull
    if (!credentialsPath.isNullOrBlank()) {
        serviceAccountCredentials.set(file(credentialsPath))
    }
    track.set("internal")
    defaultToAppBundles.set(true)
}

val publishedTrack = play.track
tasks.matching { it.name == "publishReleaseBundle" || it.name == "publishBundle" }.configureEach {
    doFirst {
        val selected = publishedTrack.orNull
        if (selected != "internal") {
            error("Meta Home only publishes to Google Play internal testing. Refusing track '$selected'.")
        }
    }
}

dependencies {
    implementation("androidx.core:core-ktx:1.17.0")
    implementation("androidx.appcompat:appcompat:1.7.1")
    implementation("com.google.android.material:material:1.13.0")
    implementation("androidx.activity:activity-ktx:1.11.0")
    implementation("androidx.security:security-crypto:1.1.0")
    implementation("com.google.android.play:app-update:2.1.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.10.2")
    implementation("com.meta.wearable:mwdat-core:1.1.1")
    implementation("com.meta.wearable:mwdat-speech:1.1.1")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20260814")
}
