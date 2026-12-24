package com.cwhateverc.metahome

import java.net.HttpURLConnection
import java.net.URL
import java.time.Instant
import java.time.temporal.ChronoUnit
import java.util.UUID

internal class MetaHomeApi(
    private val baseUrl: String,
    private val clientId: String,
    private val clientSecret: String,
) {
    fun health(): CallResult = get("/v1/health")

    fun actions(): CallResult {
        val response = request("GET", "/v1/actions", null)
        if (response.status != 200) return ApiMessages.interpret(response.status, response.body)
        return try {
            CallResult.Actions(ApiMessages.actions(response.body))
        } catch (_: org.json.JSONException) {
            CallResult.Rejected("Meta Home returned an invalid action list")
        }
    }

    fun devices(): CallResult {
        val response = request("GET", "/v1/devices", null)
        if (response.status != 200) return ApiMessages.interpret(response.status, response.body)
        return try {
            val inventory = ApiMessages.devices(response.body)
            CallResult.Devices(inventory.devices, inventory.defaultDeviceId)
        } catch (_: org.json.JSONException) {
            CallResult.Rejected("Meta Home returned an invalid Echo list")
        }
    }

    fun execute(actionId: String, deviceId: String, confirmationId: String? = null): CallResult {
        val body = ExecuteBody.json(
            UUID.randomUUID().toString(),
            actionId,
            Instant.now().truncatedTo(ChronoUnit.SECONDS).toString(),
            deviceId,
            confirmationId,
        )
        val response = request("POST", "/v1/actions/execute", body)
        return ApiMessages.interpret(response.status, response.body)
    }

    private fun get(path: String): CallResult {
        val response = request("GET", path, null)
        return ApiMessages.interpret(response.status, response.body)
    }

    private fun request(method: String, path: String, body: String?): HttpResult {
        val connection = URL(baseUrl + path).openConnection() as HttpURLConnection
        try {
            connection.requestMethod = method
            connection.connectTimeout = 10_000
            connection.readTimeout = if (method == "POST" && path == "/v1/actions/execute") 65_000 else 20_000
            connection.setRequestProperty("Accept", "application/json")
            connection.setRequestProperty("CF-Access-Client-Id", clientId)
            connection.setRequestProperty("CF-Access-Client-Secret", clientSecret)
            if (body != null) {
                connection.doOutput = true
                connection.setRequestProperty("Content-Type", "application/json")
                connection.outputStream.use { it.write(body.toByteArray(Charsets.UTF_8)) }
            }
            val status = connection.responseCode
            val stream = if (status in 200..299) connection.inputStream else connection.errorStream
            val text = stream?.bufferedReader()?.use { it.readText() }.orEmpty()
            return HttpResult(status, text)
        } finally {
            connection.disconnect()
        }
    }

    private data class HttpResult(val status: Int, val body: String)
}
