package com.cwhateverc.metahome

internal enum class PlayUpdatePhase {
    HIDDEN,
    AVAILABLE,
    WORKING,
    READY,
}

internal object PlayUpdate {
    const val COMMENT_INTERVAL_MS = 4_200L

    fun phase(
        downloaded: Boolean,
        working: Boolean,
        available: Boolean,
        inProgress: Boolean,
    ): PlayUpdatePhase = when {
        downloaded -> PlayUpdatePhase.READY
        working || inProgress -> PlayUpdatePhase.WORKING
        available -> PlayUpdatePhase.AVAILABLE
        else -> PlayUpdatePhase.HIDDEN
    }

    fun blocksApp(phase: PlayUpdatePhase): Boolean = phase != PlayUpdatePhase.HIDDEN

    fun showSpinner(phase: PlayUpdatePhase): Boolean =
        phase == PlayUpdatePhase.WORKING || phase == PlayUpdatePhase.READY

    fun showAction(phase: PlayUpdatePhase): Boolean = phase == PlayUpdatePhase.AVAILABLE
}

internal object PlayUpdateComments {
    fun nextIndex(count: Int, lastIndex: Int, randomIndex: Int): Int {
        if (count <= 0) return -1
        var index = randomIndex.mod(count)
        if (index < 0) index += count
        if (count > 1 && index == lastIndex) index = (index + 1) % count
        return index
    }
}
