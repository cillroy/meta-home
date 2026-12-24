package com.cwhateverc.metahome

import org.junit.Assert.assertEquals
import org.junit.Test

class CommandCollapseTest {
    @Test
    fun commandsStayExpandedUntilContentScrolls() {
        assertEquals(CommandCollapse.EXPANDED_MIN_HEIGHT_DP, CommandCollapse.minHeightDp(0f), 0.001f)
        assertEquals(CommandCollapse.EXPANDED_TITLE_SP, CommandCollapse.titleSizeSp(0f), 0.001f)
        assertEquals(CommandCollapse.EXPANDED_JUMP_HEIGHT_DP, CommandCollapse.jumpHeightDp(0f), 0.001f)
        assertEquals(false, CommandCollapse.hideHint(0f))
    }

    @Test
    fun commandsShrinkAsContentScrolls() {
        assertEquals(62f, CommandCollapse.minHeightDp(0.5f), 0.001f)
        assertEquals(15f, CommandCollapse.titleSizeSp(0.5f), 0.001f)
        assertEquals(CommandCollapse.COLLAPSED_MIN_HEIGHT_DP, CommandCollapse.minHeightDp(1f), 0.001f)
        assertEquals(CommandCollapse.COLLAPSED_PADDING_VERTICAL_DP, CommandCollapse.paddingVerticalDp(1f), 0.001f)
        assertEquals(CommandCollapse.COLLAPSED_ICON_DP, CommandCollapse.iconSizeDp(1f), 0.001f)
        assertEquals(CommandCollapse.COLLAPSED_JUMP_HEIGHT_DP, CommandCollapse.jumpHeightDp(1f), 0.001f)
        assertEquals(true, CommandCollapse.hideHint(0.55f))
        assertEquals(true, CommandCollapse.hideHint(1f))
    }
}
