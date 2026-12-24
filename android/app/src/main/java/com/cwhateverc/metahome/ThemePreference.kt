package com.cwhateverc.metahome

import android.content.Context
import androidx.appcompat.app.AppCompatDelegate

internal object ThemePreference {
    const val AUTO = "auto"
    const val LIGHT = "light"
    const val DARK = "dark"

    private const val PREFS = "meta_home"
    private const val KEY = "theme"

    fun read(context: Context): String {
        val saved = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString(KEY, AUTO)
        return if (saved == LIGHT || saved == DARK) saved else AUTO
    }

    fun save(context: Context, theme: String) {
        val next = if (theme == LIGHT || theme == DARK) theme else AUTO
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .edit()
            .putString(KEY, next)
            .apply()
        apply(context)
    }

    fun apply(context: Context) {
        AppCompatDelegate.setDefaultNightMode(nightMode(read(context)))
    }

    fun nightMode(theme: String): Int {
        return when (theme) {
            LIGHT -> AppCompatDelegate.MODE_NIGHT_NO
            DARK -> AppCompatDelegate.MODE_NIGHT_YES
            else -> AppCompatDelegate.MODE_NIGHT_FOLLOW_SYSTEM
        }
    }
}
