package com.cwhateverc.metahome

import android.content.Context

internal object ActionViewPreference {
    private const val PREFS = "meta_home"
    private const val KEY = "pinned_action_ids"

    fun pinnedIds(context: Context): List<String> {
        val raw = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString(KEY, null)
        return decode(raw)
    }

    fun save(context: Context, pinnedIds: List<String>) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .edit()
            .putString(KEY, encode(pinnedIds))
            .apply()
    }

    fun reset(context: Context) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .edit()
            .remove(KEY)
            .apply()
    }

    fun encode(pinnedIds: List<String>): String =
        pinnedIds.filter { it.isNotBlank() }.distinct().joinToString("\n")

    fun decode(raw: String?): List<String> {
        if (raw.isNullOrBlank()) return emptyList()
        return raw.split('\n').map { it.trim() }.filter { it.isNotBlank() }.distinct()
    }
}
