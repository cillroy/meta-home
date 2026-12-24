package com.cwhateverc.metahome

import org.junit.Assert.assertEquals
import org.junit.Test

class CommandLogTest {
    @Test
    fun newestCommandIsFirstAndTheLogStopsAtForty() {
        var json: String? = null
        repeat(45) { index ->
            json = CommandLog.appendJson(json, "turn on kitchen $index", "Done. Turn kitchen on", index.toLong())
        }
        val entries = CommandLog.decode(json)
        assertEquals(40, entries.size)
        assertEquals("turn on kitchen 44", entries.first().heard)
        assertEquals("turn on kitchen 5", entries.last().heard)
    }

    @Test
    fun corruptLogIsIgnored() {
        assertEquals(emptyList<CommandLogEntry>(), CommandLog.decode("{"))
    }
}