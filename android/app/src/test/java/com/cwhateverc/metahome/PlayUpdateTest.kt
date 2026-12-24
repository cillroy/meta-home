package com.cwhateverc.metahome

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PlayUpdateTest {
    @Test
    fun overlayStaysHiddenUntilPlayReportsAnUpdate() {
        assertEquals(
            PlayUpdatePhase.HIDDEN,
            PlayUpdate.phase(downloaded = false, working = false, available = false, inProgress = false),
        )
        assertFalse(PlayUpdate.blocksApp(PlayUpdatePhase.HIDDEN))
        assertFalse(PlayUpdate.showSpinner(PlayUpdatePhase.HIDDEN))
        assertFalse(PlayUpdate.showAction(PlayUpdatePhase.HIDDEN))
    }

    @Test
    fun availableUpdateBlocksTheAppUntilTheUserStartsIt() {
        val phase = PlayUpdate.phase(
            downloaded = false,
            working = false,
            available = true,
            inProgress = false,
        )
        assertEquals(PlayUpdatePhase.AVAILABLE, phase)
        assertTrue(PlayUpdate.blocksApp(phase))
        assertFalse(PlayUpdate.showSpinner(phase))
        assertTrue(PlayUpdate.showAction(phase))
    }

    @Test
    fun downloadAndInstallKeepTheBlockingSpinnerUp() {
        val downloading = PlayUpdate.phase(
            downloaded = false,
            working = true,
            available = true,
            inProgress = false,
        )
        val resumed = PlayUpdate.phase(
            downloaded = false,
            working = false,
            available = false,
            inProgress = true,
        )
        assertEquals(PlayUpdatePhase.WORKING, downloading)
        assertEquals(PlayUpdatePhase.WORKING, resumed)
        assertTrue(PlayUpdate.blocksApp(downloading))
        assertTrue(PlayUpdate.showSpinner(downloading))
        assertFalse(PlayUpdate.showAction(downloading))
    }

    @Test
    fun downloadedUpdateStaysBlockedUntilRestart() {
        val phase = PlayUpdate.phase(
            downloaded = true,
            working = false,
            available = true,
            inProgress = false,
        )
        assertEquals(PlayUpdatePhase.READY, phase)
        assertTrue(PlayUpdate.blocksApp(phase))
        assertTrue(PlayUpdate.showSpinner(phase))
        assertFalse(PlayUpdate.showAction(phase))
    }

    @Test
    fun cheekyCommentsSkipThePreviousLine() {
        assertEquals(-1, PlayUpdateComments.nextIndex(0, -1, 0))
        assertEquals(0, PlayUpdateComments.nextIndex(1, 0, 0))
        assertEquals(2, PlayUpdateComments.nextIndex(4, 1, 2))
        assertEquals(2, PlayUpdateComments.nextIndex(4, 1, 1))
        assertEquals(0, PlayUpdateComments.nextIndex(4, 3, 3))
    }
}
