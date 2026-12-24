package com.cwhateverc.metahome

import org.junit.Assert.assertEquals
import org.junit.Test

class CommandIconsTest {
    private val actions = listOf(
        HomeAction("kitchen_on", "Turn kitchen on", listOf("kitchen on", "turn on kitchen")),
        HomeAction("front_door_unlock", "Unlock front door", listOf("unlock front door")),
        HomeAction("good_night", "Good night", listOf("good night")),
    )

    @Test
    fun mapsKnownOperationsToAdminStyleIcons() {
        assertEquals("on", CommandIcons.operation("kitchen_on"))
        assertEquals("unlock", CommandIcons.operation("front_door_unlock"))
        assertEquals(R.drawable.ic_power_24, CommandIcons.drawableForAction("kitchen_on"))
        assertEquals(R.drawable.ic_moon_24, CommandIcons.drawableForAction("porch_off"))
        assertEquals(R.drawable.ic_lock_24, CommandIcons.drawableForAction("front_door_lock"))
        assertEquals(R.drawable.ic_unlock_24, CommandIcons.drawableForAction("front_door_unlock"))
        assertEquals(R.drawable.ic_door_open_24, CommandIcons.drawableForAction("garage_open"))
        assertEquals(R.drawable.ic_door_24, CommandIcons.drawableForAction("garage_close"))
        assertEquals(R.drawable.ic_hash_24, CommandIcons.drawableForAction("good_night"))
    }

    @Test
    fun historyUsesTheMatchedCommandIconOrAClock() {
        assertEquals(R.drawable.ic_power_24, CommandIcons.drawableForHistory("turn kitchen on", actions))
        assertEquals(R.drawable.ic_unlock_24, CommandIcons.drawableForHistory("unlock front door", actions))
        assertEquals(R.drawable.ic_hash_24, CommandIcons.drawableForHistory("good night", actions))
        assertEquals(R.drawable.ic_clock_24, CommandIcons.drawableForHistory("yes", actions))
        assertEquals(R.drawable.ic_clock_24, CommandIcons.drawableForHistory("", actions))
    }
}
