package com.cwhateverc.metahome

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

internal data class CommandLogEntry(
    val at: Long,
    val heard: String,
    val result: String,
)

internal object CommandLog {
    private const val PREFS = "meta_home_command_log"
    private const val KEY = "entries"
    private const val MAX = 40

    fun append(context: Context, heard: String, result: String) {
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val updated = appendJson(prefs.getString(KEY, null), heard, result, System.currentTimeMillis())
        prefs.edit().putString(KEY, updated).commit()
    }

    fun entries(context: Context): List<CommandLogEntry> {
        val json = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString(KEY, null)
        return decode(json)
    }

    fun appendJson(existing: String?, heard: String, result: String, at: Long): String {
        val next = JSONArray()
        next.put(JSONObject().put("at", at).put("heard", heard.take(200)).put("result", result.take(300)))
        decode(existing).take(MAX - 1).forEach { entry ->
            next.put(JSONObject().put("at", entry.at).put("heard", entry.heard).put("result", entry.result))
        }
        return next.toString()
    }

    fun decode(json: String?): List<CommandLogEntry> {
        if (json.isNullOrBlank()) return emptyList()
        return try {
            val array = JSONArray(json)
            (0 until array.length()).mapNotNull { index ->
                val item = array.optJSONObject(index) ?: return@mapNotNull null
                CommandLogEntry(
                    at = item.optLong("at"),
                    heard = item.optString("heard"),
                    result = item.optString("result"),
                )
            }
        } catch (_: Exception) {
            emptyList()
        }
    }
}
