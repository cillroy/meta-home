package com.cwhateverc.metahome

import org.junit.Assert.assertEquals
import org.junit.Test

class HeaderCollapseTest {
    @Test
    fun titleStaysExpandedUntilContentScrolls() {
        assertEquals(0f, HeaderCollapse.progress(0, 72f), 0.001f)
        assertEquals(HeaderCollapse.EXPANDED_TITLE_SP, HeaderCollapse.titleSizeSp(0f), 0.001f)
        assertEquals(HeaderCollapse.EXPANDED_PADDING_TOP_DP, HeaderCollapse.paddingTopDp(0f), 0.001f)
        assertEquals(HeaderCollapse.EXPANDED_ICON_DP, HeaderCollapse.iconSizeDp(0f), 0.001f)
    }

    @Test
    fun titleShrinksAsContentScrolls() {
        assertEquals(0.5f, HeaderCollapse.progress(36, 72f), 0.001f)
        assertEquals(28f, HeaderCollapse.titleSizeSp(0.5f), 0.001f)
        assertEquals(1f, HeaderCollapse.progress(200, 72f), 0.001f)
        assertEquals(HeaderCollapse.COLLAPSED_TITLE_SP, HeaderCollapse.titleSizeSp(1f), 0.001f)
        assertEquals(HeaderCollapse.COLLAPSED_PADDING_BOTTOM_DP, HeaderCollapse.paddingBottomDp(1f), 0.001f)
        assertEquals(HeaderCollapse.COLLAPSED_ICON_DP, HeaderCollapse.iconSizeDp(1f), 0.001f)
        assertEquals(false, HeaderCollapse.solidBackground(0f))
        assertEquals(true, HeaderCollapse.solidBackground(0.5f))
        assertEquals(true, HeaderCollapse.solidBackground(1f))
    }
}
