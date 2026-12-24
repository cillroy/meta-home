package com.cwhateverc.metahome

import org.junit.Assert.assertEquals
import org.junit.Test

class ActionBoardTest {
    private val actions = listOf(
        HomeAction("christmas_off", "Turn christmas off", listOf("christmas off")),
        HomeAction("christmas_on", "Turn christmas on", listOf("christmas on")),
        HomeAction("front_door_lock", "Lock front door", listOf("lock front door")),
        HomeAction("front_door_unlock", "Unlock front door", listOf("unlock front door")),
        HomeAction("kitchen_on", "Turn kitchen on", listOf("kitchen on")),
        HomeAction("good_night", "Good night", listOf("good night")),
    )

    @Test
    fun groupsLockAndUnlockWithTheSameDevice() {
        val groups = ActionBoard.grouped(actions)
        assertEquals(
            listOf("christmas", "front_door", "kitchen", "good_night"),
            groups.map { it.key },
        )
        assertEquals("Front Door", groups[1].label)
        assertEquals(
            listOf("front_door_lock", "front_door_unlock"),
            groups[1].actions.map { it.id },
        )
        assertEquals(listOf("christmas_on", "christmas_off"), groups[0].actions.map { it.id })
    }

    @Test
    fun pinnedHomeViewKeepsChosenOrderAndHidesTheRest() {
        val pinned = listOf("front_door_unlock", "kitchen_on", "front_door_lock")
        assertEquals(pinned, ActionBoard.homeActions(actions, pinned).map { it.id })
        assertEquals(
            listOf("front_door", "kitchen", "front_door"),
            ActionBoard.homeGroups(actions, pinned).map { it.key },
        )
    }

    @Test
    fun emptyPinsShowEveryEnabledActionGrouped() {
        assertEquals(
            listOf(
                "christmas_on",
                "christmas_off",
                "front_door_lock",
                "front_door_unlock",
                "kitchen_on",
                "good_night",
            ),
            ActionBoard.homeActions(actions, emptyList()).map { it.id },
        )
    }

    @Test
    fun pinMoveAndResetStayLocalToTheSavedOrder() {
        val pinned = ActionBoard.togglePin(emptyList(), "front_door_lock")
        val both = ActionBoard.togglePin(pinned, "front_door_unlock")
        assertEquals(listOf("front_door_lock", "front_door_unlock"), both)
        assertEquals(
            listOf("front_door_unlock", "front_door_lock"),
            ActionBoard.movePin(both, "front_door_unlock", -1),
        )
        assertEquals(listOf("front_door_unlock"), ActionBoard.togglePin(both, "front_door_lock"))
        assertEquals(listOf("kitchen_on"), ActionViewPreference.decode("kitchen_on\nkitchen_on\n"))
    }
}
