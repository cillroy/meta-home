package com.cwhateverc.metahome

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class GreetingPreferenceTest {
    @Test
    fun greetingStaysOnUntilItIsTurnedOff() {
        assertTrue(GreetingPreference.enabled(null))
        assertTrue(GreetingPreference.enabled(true))
        assertFalse(GreetingPreference.enabled(false))
    }
}
