package com.cwhateverc.metahome

import android.content.Context

internal object GreetingPreference {
    private const val PREFS = "meta_home"
    private const val KEY = "ready_greeting"

    fun enabled(context: Context): Boolean {
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        return enabled(if (prefs.contains(KEY)) prefs.getBoolean(KEY, true) else null)
    }

    fun save(context: Context, enabled: Boolean) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .edit()
            .putBoolean(KEY, enabled)
            .apply()
    }

    fun enabled(saved: Boolean?): Boolean = saved != false
}
