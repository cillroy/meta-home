package com.cwhateverc.metahome

internal object CommandIcons {
    private val operations = listOf("unlock", "lock", "open", "close", "off", "on")

    fun operation(actionId: String): String? =
        operations.firstOrNull { actionId.endsWith("_$it") && actionId.length > it.length + 1 }

    fun drawableForAction(actionId: String): Int = when (operation(actionId)) {
        "on" -> R.drawable.ic_power_24
        "off" -> R.drawable.ic_moon_24
        "lock" -> R.drawable.ic_lock_24
        "unlock" -> R.drawable.ic_unlock_24
        "open" -> R.drawable.ic_door_open_24
        "close" -> R.drawable.ic_door_24
        else -> R.drawable.ic_hash_24
    }

    fun drawableForHistory(heard: String, actions: List<HomeAction>): Int {
        val actionId = PhraseNormalizer.actionId(heard, actions) ?: return R.drawable.ic_clock_24
        return drawableForAction(actionId)
    }
}
