package com.cwhateverc.metahome

import androidx.appcompat.app.AppCompatDelegate
import org.junit.Assert.assertEquals
import org.junit.Test

class ThemePreferenceTest {
    @Test
    fun nightModeFollowsTheSavedChoice() {
        assertEquals(AppCompatDelegate.MODE_NIGHT_FOLLOW_SYSTEM, ThemePreference.nightMode("auto"))
        assertEquals(AppCompatDelegate.MODE_NIGHT_NO, ThemePreference.nightMode("light"))
        assertEquals(AppCompatDelegate.MODE_NIGHT_YES, ThemePreference.nightMode("dark"))
        assertEquals(AppCompatDelegate.MODE_NIGHT_FOLLOW_SYSTEM, ThemePreference.nightMode("other"))
    }
}
