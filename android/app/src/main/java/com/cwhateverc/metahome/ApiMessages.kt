package com.cwhateverc.metahome

import org.json.JSONException
import org.json.JSONObject

internal object ExecuteBody {
    const val SOURCE = "android-debug"

    fun json(
        requestId: String,
        actionId: String,
        timestamp: String,
        deviceId: String? = null,
        confirmationId: String? = null,
    ): String {
        return buildString {
            append("{\"requestId\":")
            append(jsonString(requestId))
            append(",\"actionId\":")
            append(jsonString(actionId))
            if (deviceId != null) {
                append(",\"deviceId\":")
                append(jsonString(deviceId))
            }
            if (confirmationId != null) {
                append(",\"confirmationId\":")
                append(jsonString(confirmationId))
            }
            append(",\"source\":")
            append(jsonString(SOURCE))
            append(",\"clientTimestamp\":")
            append(jsonString(timestamp))
            append("}")
        }
    }

    private fun jsonString(value: String): String = buildString {
        append('"')
        for (c in value) {
            when (c) {
                '\\' -> append("\\\\")
                '"' -> append("\\\"")
                '\n' -> append("\\n")
                '\r' -> append("\\r")
                else -> append(c)
            }
        }
        append('"')
    }
}

internal data class HomeAction(
    val id: String,
    val description: String,
    val phrases: List<String> = emptyList(),
)

internal data class EchoInventory(
    val devices: List<EchoDevice>,
    val defaultDeviceId: String? = null,
)

internal object EchoTarget {
    fun choose(online: List<EchoDevice>, savedId: String?, defaultId: String?): EchoDevice? {
        return online.firstOrNull { it.id == savedId }
            ?: online.firstOrNull { it.id == defaultId }
            ?: online.firstOrNull()
    }
}

internal data class EchoDevice(
    val id: String,
    val name: String,
    val family: String,
    val type: String,
    val online: Boolean,
) {
    override fun toString(): String = if (online) name else "$name (offline)"
}

internal data class PendingConfirmation(
    val actionId: String,
    val confirmationId: String,
    val expiresAt: Long,
)

internal sealed class CallResult {
    data class Ready(val version: String) : CallResult()
    data class Actions(val actions: List<HomeAction>) : CallResult()
    data class Devices(
        val devices: List<EchoDevice>,
        val defaultDeviceId: String? = null,
    ) : CallResult()
    data class Accepted(val message: String) : CallResult()
    data class NeedsConfirmation(val confirmationId: String, val spoken: String) : CallResult()
    data class Rejected(val spoken: String) : CallResult()
}

internal object ApiMessages {
    private val actionIdPattern = Regex("^[a-z0-9_]+$")

    fun interpret(status: Int, body: String): CallResult {
        val code = field(body, "code")
        val accepted = Regex(""""accepted"\s*:\s*(true|false)""")
            .find(body)?.groupValues?.get(1) == "true"
        val confirmationId = field(body, "confirmationId")
        return when {
            code == "confirmation_required" && !confirmationId.isNullOrBlank() ->
                CallResult.NeedsConfirmation(
                    confirmationId,
                    field(body, "message") ?: "Say yes to continue.",
                )
            code == "confirmation_required" ->
                CallResult.Rejected(field(body, "message") ?: "Say yes again.")
            status == 200 && accepted -> CallResult.Accepted(field(body, "message") ?: "Done")
            status == 200 && field(body, "status") == "ok" ->
                CallResult.Ready(field(body, "version") ?: "")
            code == "unauthorized" || status == 401 || status == 403 ->
                CallResult.Rejected("Not authorized")
            code == "unknown_action" || code == "invalid_request" ->
                CallResult.Rejected("I didn't understand")
            code == "unknown_device" -> CallResult.Rejected("That Echo is no longer available")
            code == "device_unavailable" -> CallResult.Rejected("That Echo is offline")
            code == "action_blocked" -> CallResult.Rejected("That action is off")
            code == "rate_limited" -> CallResult.Rejected("Too many requests")
            code == "alexa_unavailable" -> {
                val message = field(body, "message")?.trim().orEmpty()
                CallResult.Rejected(if (message.isEmpty()) "Alexa didn't respond" else message)
            }
            else -> CallResult.Rejected("Can't reach Meta Home")
        }
    }

    fun actions(body: String): List<HomeAction> {
        val array = JSONObject(body).getJSONArray("actions")
        return (0 until array.length()).map { index ->
            val item = array.getJSONObject(index)
            val id = item.getString("id")
            val description = item.getString("description")
            if (!actionIdPattern.matches(id) || description.isBlank()) {
                throw JSONException("Invalid action entry")
            }
            val phraseArray = if (item.has("phrases")) item.getJSONArray("phrases") else null
            val phrases = if (phraseArray == null) {
                emptyList()
            } else {
                (0 until phraseArray.length()).map { phraseIndex ->
                    val phrase = phraseArray.get(phraseIndex)
                    if (phrase !is String || phrase.isBlank()) throw JSONException("Invalid action phrase")
                    phrase
                }
            }
            HomeAction(id, description, phrases)
        }
    }

    fun devices(body: String): EchoInventory {
        val deviceIdPattern = Regex("^[a-f0-9]{64}$")
        val payload = JSONObject(body)
        val array = payload.getJSONArray("devices")
        val devices = (0 until array.length()).map { index ->
            val item = array.getJSONObject(index)
            val id = item.getString("id")
            val name = item.getString("name")
            if (!deviceIdPattern.matches(id) || name.isBlank()) {
                throw JSONException("Invalid Echo device entry")
            }
            EchoDevice(
                id = id,
                name = name,
                family = item.optString("family"),
                type = item.optString("type"),
                online = item.getBoolean("online"),
            )
        }
        val defaultDeviceId = payload.optString("defaultDeviceId").trim().ifEmpty { null }
        if (defaultDeviceId != null && !deviceIdPattern.matches(defaultDeviceId)) {
            throw JSONException("Invalid default Echo id")
        }
        return EchoInventory(devices, defaultDeviceId)
    }

    fun baseUrl(raw: String): String? {
        val trimmed = raw.trim().trimEnd('/')
        val host = trimmed.removePrefix("https://")
        if (!trimmed.startsWith("https://") || host.isEmpty() || host.contains("://") || host.contains(' ')) {
            return null
        }
        return trimmed
    }

    private fun field(body: String, name: String): String? {
        val match = Regex(""""$name"\s*:\s*"((?:\\.|[^"\\])*)"""").find(body) ?: return null
        return unescape(match.groupValues[1])
    }

    private fun unescape(value: String): String {
        return value.replace("\\\"", "\"").replace("\\\\", "\\")
    }
}
