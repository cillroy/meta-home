package com.cwhateverc.metahome

internal object CommandCollapse {
    const val EXPANDED_MIN_HEIGHT_DP = 72f
    const val COLLAPSED_MIN_HEIGHT_DP = 52f
    const val EXPANDED_PADDING_VERTICAL_DP = 14f
    const val COLLAPSED_PADDING_VERTICAL_DP = 8f
    const val EXPANDED_TITLE_SP = 16f
    const val COLLAPSED_TITLE_SP = 14f
    const val EXPANDED_ICON_DP = 24f
    const val COLLAPSED_ICON_DP = 20f
    const val EXPANDED_JUMP_HEIGHT_DP = 48f
    const val COLLAPSED_JUMP_HEIGHT_DP = 40f
    const val EXPANDED_JUMP_PADDING_DP = 8f
    const val COLLAPSED_JUMP_PADDING_DP = 4f
    const val HIDE_HINT_PROGRESS = 0.55f

    fun minHeightDp(progress: Float): Float =
        HeaderCollapse.lerp(EXPANDED_MIN_HEIGHT_DP, COLLAPSED_MIN_HEIGHT_DP, progress)

    fun paddingVerticalDp(progress: Float): Float =
        HeaderCollapse.lerp(EXPANDED_PADDING_VERTICAL_DP, COLLAPSED_PADDING_VERTICAL_DP, progress)

    fun titleSizeSp(progress: Float): Float =
        HeaderCollapse.lerp(EXPANDED_TITLE_SP, COLLAPSED_TITLE_SP, progress)

    fun iconSizeDp(progress: Float): Float =
        HeaderCollapse.lerp(EXPANDED_ICON_DP, COLLAPSED_ICON_DP, progress)

    fun jumpHeightDp(progress: Float): Float =
        HeaderCollapse.lerp(EXPANDED_JUMP_HEIGHT_DP, COLLAPSED_JUMP_HEIGHT_DP, progress)

    fun jumpPaddingDp(progress: Float): Float =
        HeaderCollapse.lerp(EXPANDED_JUMP_PADDING_DP, COLLAPSED_JUMP_PADDING_DP, progress)

    fun hideHint(progress: Float): Boolean = progress >= HIDE_HINT_PROGRESS
}
