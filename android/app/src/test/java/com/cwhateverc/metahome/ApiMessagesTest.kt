package com.cwhateverc.metahome

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ApiMessagesTest {
    @Test
    fun executeBodyMatchesTheContract() {
        val json = ExecuteBody.json(
            "11111111-1111-4111-8111-111111111111",
            "porch_lights_on",
            "2026-12-11T22:25:29Z",
        )
        assertEquals(
            """{"requestId":"11111111-1111-4111-8111-111111111111","actionId":"porch_lights_on","source":"android-debug","clientTimestamp":"2026-12-11T22:25:29Z"}""",
            json,
        )
    }

    @Test
    fun executeBodyIncludesSelectedEchoId() {
        val json = ExecuteBody.json(
            "11111111-1111-4111-8111-111111111111",
            "porch_lights_on",
            "2026-12-11T22:25:29Z",
            "a".repeat(64),
        )
        assertTrue(json.contains(""""deviceId":"${"a".repeat(64)}""""))
    }

    @Test
    fun confirmationResponseKeepsTheSingleUseId() {
        val result = ApiMessages.interpret(
            409,
            """{"requestId":"11111111-1111-4111-8111-111111111111","accepted":false,"confirmationId":"22222222-2222-4222-8222-222222222222","error":{"code":"confirmation_required","message":"Say yes to lock the front door."}}""",
        )
        val confirmation = result as CallResult.NeedsConfirmation
        assertEquals("22222222-2222-4222-8222-222222222222", confirmation.confirmationId)
        assertEquals("Say yes to lock the front door.", confirmation.spoken)
    }

    @Test
    fun successAndFailuresStayShort() {
        assertTrue(ApiMessages.interpret(200, """{"accepted":true,"message":"Turn porch lights on"}""") is CallResult.Accepted)
        assertEquals("Not authorized", (ApiMessages.interpret(401, """{"error":{"code":"unauthorized"}}""") as CallResult.Rejected).spoken)
        assertEquals("Not authorized", (ApiMessages.interpret(403, "<html>Cloudflare Access</html>") as CallResult.Rejected).spoken)
        assertEquals("I didn't understand", (ApiMessages.interpret(404, """{"error":{"code":"unknown_action"}}""") as CallResult.Rejected).spoken)
        assertEquals("Alexa didn't respond", (ApiMessages.interpret(502, """{"error":{"code":"alexa_unavailable"}}""") as CallResult.Rejected).spoken)
        assertEquals(
            "Save the Alexa unlock voice code in admin.",
            (ApiMessages.interpret(409, """{"error":{"code":"alexa_unavailable","message":"Save the Alexa unlock voice code in admin."}}""") as CallResult.Rejected).spoken,
        )
    }

    @Test
    fun actionListKeepsOnlyIdsFromTheServer() {
        val actions = ApiMessages.actions(
            """{"actions":[{"id":"porch_lights_off","description":"Turn porch lights off","phrases":["turn off the porch lights"]},{"id":"porch_lights_on","description":"Turn porch lights on","phrases":["turn on the porch lights","porch lights on"]}]}""",
        )
        assertEquals(listOf("porch_lights_off", "porch_lights_on"), actions.map { it.id })
        assertEquals(listOf("turn on the porch lights", "porch lights on"), actions.last().phrases)
    }

    @Test
    fun phraseNormalizerUsesOnlyPhrasesFromTheServerCatalog() {
        val actions = listOf(
            HomeAction("desk_lamp_on", "Turn desk lamp on", listOf("turn on the desk lamp")),
        )
        assertEquals("desk_lamp_on", PhraseNormalizer.actionId("  TURN   ON THE DESK LAMP ", actions))
        assertNull(PhraseNormalizer.actionId("turn on the porch lights", actions))
    }

    @Test
    fun echoListParsesOnlyTheSafePublicFields() {
        val inventory = ApiMessages.devices(
            """{"devices":[{"id":"${"a".repeat(64)}","name":"Kitchen Echo","family":"ECHO","type":"ECHO_DOT","online":true}]}""",
        )
        assertEquals(1, inventory.devices.size)
        assertEquals("Kitchen Echo", inventory.devices.single().name)
        assertTrue(inventory.devices.single().online)
        assertNull(inventory.defaultDeviceId)
    }

    @Test
    fun echoListReadsTheHouseholdDefaultId() {
        val inventory = ApiMessages.devices(
            """{"defaultDeviceId":"${"b".repeat(64)}","devices":[{"id":"${"a".repeat(64)}","name":"Kitchen Echo","family":"ECHO","type":"ECHO_DOT","online":true}]}""",
        )
        assertEquals("b".repeat(64), inventory.defaultDeviceId)
    }

    @Test
    fun phoneSelectionOverridesHouseholdDefault() {
        val kitchen = EchoDevice("a".repeat(64), "Kitchen Echo", "ECHO", "ECHO_DOT", true)
        val garage = EchoDevice("b".repeat(64), "Garage Echo", "ECHO", "ECHO_DOT", true)
        val online = listOf(kitchen, garage)
        assertEquals(garage, EchoTarget.choose(online, garage.id, kitchen.id))
        assertEquals(kitchen, EchoTarget.choose(online, null, kitchen.id))
        assertEquals(kitchen, EchoTarget.choose(online, "c".repeat(64), kitchen.id))
        assertEquals(kitchen, EchoTarget.choose(online, null, null))
    }

    @Test
    fun baseUrlMustBeHttps() {
        assertEquals("https://home.example.com", ApiMessages.baseUrl("https://home.example.com/"))
        assertNull(ApiMessages.baseUrl("http://home.example.com"))
        assertNull(ApiMessages.baseUrl("home.example.com"))
    }
}
