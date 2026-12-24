package com.cwhateverc.metahome

import android.Manifest
import android.app.Application
import android.content.pm.PackageManager
import android.os.Build
import android.util.Log
import com.meta.wearable.dat.core.Wearables

class MetaHomeApplication : Application() {
    var datReady = false
        private set

    var datInitializationError: String? = null
        private set

    internal val voice = VoiceRuntime(this)

    @Volatile
    var commandsBlocked = false

    override fun onCreate() {
        super.onCreate()
        ThemePreference.apply(this)
        ensureDatInitialized()
    }

    fun needsBluetoothPermission(): Boolean {
        return Build.VERSION.SDK_INT >= Build.VERSION_CODES.S &&
            checkSelfPermission(Manifest.permission.BLUETOOTH_CONNECT) != PackageManager.PERMISSION_GRANTED
    }

    fun ensureDatInitialized() {
        if (datReady || datInitializationError != null) return
        if (needsBluetoothPermission()) {
            Log.w(VOICE_TAG, "bluetooth_connect_permission=missing")
            return
        }
        Log.i(VOICE_TAG, "bluetooth_connect_permission=granted")
        Wearables.initialize(this)
            .onSuccess {
                datReady = true
                Log.i(VOICE_TAG, "dat_initialized")
                voice.start()
            }
            .onFailure { error, _ ->
                datInitializationError = error.description
                Log.e(VOICE_TAG, "dat_initialization_failed: ${error.description}")
            }
    }

    private companion object {
        const val VOICE_TAG = "MetaHomeVoice"
    }
}
