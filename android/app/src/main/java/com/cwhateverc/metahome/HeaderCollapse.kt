package com.cwhateverc.metahome

internal object HeaderCollapse {
    const val EXPANDED_TITLE_SP = 32f
    const val COLLAPSED_TITLE_SP = 24f
    const val EXPANDED_PADDING_TOP_DP = 8f
    const val COLLAPSED_PADDING_TOP_DP = 2f
    const val EXPANDED_PADDING_BOTTOM_DP = 8f
    const val COLLAPSED_PADDING_BOTTOM_DP = 4f
    const val COLLAPSE_DISTANCE_DP = 72f
    const val EXPANDED_ICON_DP = 36f
    const val COLLAPSED_ICON_DP = 28f

    fun progress(scrollY: Int, collapseDistancePx: Float): Float {
        if (collapseDistancePx <= 0f) return 1f
        return (scrollY / collapseDistancePx).coerceIn(0f, 1f)
    }

    fun lerp(start: Float, end: Float, progress: Float): Float {
        val t = progress.coerceIn(0f, 1f)
        return start + (end - start) * t
    }

    fun titleSizeSp(progress: Float): Float =
        lerp(EXPANDED_TITLE_SP, COLLAPSED_TITLE_SP, progress)

    fun paddingTopDp(progress: Float): Float =
        lerp(EXPANDED_PADDING_TOP_DP, COLLAPSED_PADDING_TOP_DP, progress)

    fun paddingBottomDp(progress: Float): Float =
        lerp(EXPANDED_PADDING_BOTTOM_DP, COLLAPSED_PADDING_BOTTOM_DP, progress)

    fun solidBackground(progress: Float): Boolean = progress > 0f

    fun iconSizeDp(progress: Float): Float =
        lerp(EXPANDED_ICON_DP, COLLAPSED_ICON_DP, progress)
}
