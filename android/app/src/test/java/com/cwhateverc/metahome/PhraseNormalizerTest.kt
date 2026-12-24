package com.cwhateverc.metahome

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PhraseNormalizerTest {
    private val actions = listOf(
        HomeAction(
            id = "porch_lights_on",
            description = "Turn porch lights on",
            phrases = listOf("turn on the porch lights", "porch lights on"),
        ),
        HomeAction(
            id = "porch_lights_off",
            description = "Turn porch lights off",
            phrases = listOf("turn off the porch lights", "porch lights off"),
        ),
    )

    @Test
    fun mapsPhrasesFromServerCatalog() {
        assertEquals("porch_lights_on", PhraseNormalizer.actionId("Turn on the porch lights", actions))
        assertEquals("porch_lights_on", PhraseNormalizer.actionId("  porch   lights on ", actions))
        assertEquals("porch_lights_off", PhraseNormalizer.actionId("turn off the porch lights", actions))
        assertEquals("porch_lights_off", PhraseNormalizer.actionId("Porch lights off", actions))
        assertEquals("porch_lights_off", PhraseNormalizer.actionId("Turn off the porch lights.", actions))
        assertEquals("porch_lights_on", PhraseNormalizer.actionId("turn the porch lights on", actions))
        assertEquals("porch_lights_on", PhraseNormalizer.actionId("turn porch lights on", actions))
        assertEquals("porch_lights_off", PhraseNormalizer.actionId("porch lights off", actions))
    }

    @Test
    fun kitchenOnOffWordOrdersShareTheSavedName() {
        val actions = listOf(
            HomeAction(
                id = "kitchen_on",
                description = "Turn kitchen on",
                phrases = listOf("turn on kitchen", "turn on the kitchen", "kitchen on"),
            ),
            HomeAction(
                id = "kitchen_off",
                description = "Turn kitchen off",
                phrases = listOf("turn off kitchen", "turn off the kitchen", "kitchen off"),
            ),
        )
        assertEquals("kitchen_on", PhraseNormalizer.actionId("turn on kitchen", actions))
        assertEquals("kitchen_on", PhraseNormalizer.actionId("turn on the kitchen", actions))
        assertEquals("kitchen_on", PhraseNormalizer.actionId("kitchen on", actions))
        assertEquals("kitchen_on", PhraseNormalizer.actionId("turn kitchen on", actions))
        assertEquals("kitchen_on", PhraseNormalizer.actionId("turn the kitchen on", actions))
        assertEquals("kitchen_off", PhraseNormalizer.actionId("turn kitchen off", actions))
        assertEquals("kitchen_off", PhraseNormalizer.actionId("kitchen off", actions))
    }

    @Test
    fun missedCommandSuggestsOneWorkingPhrase() {
        val kitchen = listOf(
            HomeAction(
                id = "kitchen_on",
                description = "Turn kitchen on",
                phrases = listOf("turn on kitchen", "turn on the kitchen", "kitchen on"),
            ),
            HomeAction(
                id = "kitchen_off",
                description = "Turn kitchen off",
                phrases = listOf("turn off kitchen", "kitchen off"),
            ),
            HomeAction(
                id = "porch_lights_on",
                description = "Turn porch lights on",
                phrases = listOf("turn on the porch lights", "porch lights on"),
            ),
        )
        assertEquals("kitchen on", PhraseNormalizer.examplePhrase("turn on the kitchen lights", kitchen))
        assertEquals("porch lights on", PhraseNormalizer.examplePhrase("turn on porch", kitchen))
        assertEquals("kitchen on", PhraseNormalizer.examplePhrase("unlock the front door", kitchen))
    }

    @Test
    fun lockAndOpenUseTheSavedNameInEitherOrder() {
        val door = listOf(
            HomeAction("front_door_lock", "Lock front door", listOf("lock the front door", "front door lock")),
            HomeAction("front_door_unlock", "Unlock front door", listOf("unlock the front door")),
            HomeAction("garage_open", "Open garage", listOf("open the garage")),
            HomeAction("garage_close", "Close garage", listOf("close the garage")),
        )
        assertEquals("front_door_lock", PhraseNormalizer.actionId("lock the front door", door))
        assertEquals("front_door_lock", PhraseNormalizer.actionId("lock front door", door))
        assertEquals("front_door_unlock", PhraseNormalizer.actionId("front door unlock", door))
        assertEquals("garage_open", PhraseNormalizer.actionId("open the garage", door))
        assertEquals("garage_close", PhraseNormalizer.actionId("the garage close", door))
        assertNull(PhraseNormalizer.actionId("unlock the garage", door))
        assertTrue(PhraseNormalizer.isConfirmation("Yes"))
        assertTrue(PhraseNormalizer.isConfirmation("confirm."))
        assertFalse(PhraseNormalizer.isConfirmation("yes lock it"))
    }

    @Test
    fun unknownAndAmbiguousPhrasesFailClosed() {
        assertNull(PhraseNormalizer.actionId("", actions))
        assertNull(PhraseNormalizer.actionId("porch lights", actions))
        assertNull(PhraseNormalizer.actionId("unlock the front door", actions))
        assertNull(PhraseNormalizer.actionId("turn on the porch lights please", actions))
        assertNull(PhraseNormalizer.actionId("turn on porch", actions))
        assertNull(
            PhraseNormalizer.actionId(
                "porch lights on",
                actions + HomeAction("lights_on", "Turn lights on", listOf("porch lights on")),
            ),
        )
    }
}
