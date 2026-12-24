package com.cwhateverc.metahome

/**
 * Groups catalog actions by the device prefix in the action id and applies
 * the phone's local pin order. Voice matching still uses the full catalog.
 */
internal object ActionBoard {
    private val operations = listOf("unlock", "lock", "open", "close", "off", "on")

    data class DeviceGroup(
        val key: String,
        val label: String,
        val actions: List<HomeAction>,
    )

    fun deviceKey(actionId: String): String {
        for (operation in operations) {
            val suffix = "_$operation"
            if (actionId.endsWith(suffix) && actionId.length > suffix.length) {
                return actionId.removeSuffix(suffix)
            }
        }
        return actionId
    }

    fun deviceLabel(key: String): String =
        key.split('_')
            .filter { it.isNotBlank() }
            .joinToString(" ") { part ->
                part.replaceFirstChar { ch -> ch.uppercase() }
            }
            .ifBlank { key }

    fun grouped(actions: List<HomeAction>): List<DeviceGroup> {
        val buckets = linkedMapOf<String, MutableList<HomeAction>>()
        for (action in actions) {
            buckets.getOrPut(deviceKey(action.id)) { mutableListOf() }.add(action)
        }
        return buckets.map { (key, items) ->
            DeviceGroup(key, deviceLabel(key), items.sortedWith(actionOrder))
        }
    }

    fun homeActions(actions: List<HomeAction>, pinnedIds: List<String>): List<HomeAction> {
        if (pinnedIds.isEmpty()) return grouped(actions).flatMap { it.actions }
        val byId = actions.associateBy { it.id }
        return pinnedIds.mapNotNull { byId[it] }
    }

    fun homeGroups(actions: List<HomeAction>, pinnedIds: List<String>): List<DeviceGroup> {
        val visible = homeActions(actions, pinnedIds)
        if (pinnedIds.isEmpty()) return grouped(visible)
        val groups = mutableListOf<DeviceGroup>()
        for (action in visible) {
            val key = deviceKey(action.id)
            val last = groups.lastOrNull()
            if (last != null && last.key == key) {
                groups[groups.lastIndex] = last.copy(actions = last.actions + action)
            } else {
                groups += DeviceGroup(key, deviceLabel(key), listOf(action))
            }
        }
        return groups
    }

    fun togglePin(pinnedIds: List<String>, actionId: String): List<String> {
        return if (actionId in pinnedIds) pinnedIds.filterNot { it == actionId } else pinnedIds + actionId
    }

    fun movePin(pinnedIds: List<String>, actionId: String, delta: Int): List<String> {
        val index = pinnedIds.indexOf(actionId)
        val next = index + delta
        if (index < 0 || next !in pinnedIds.indices) return pinnedIds
        val moved = pinnedIds.toMutableList()
        val item = moved.removeAt(index)
        moved.add(next, item)
        return moved
    }

    private val actionOrder = compareBy<HomeAction> { action ->
        val operation = operations.firstOrNull { action.id.endsWith("_$it") }
        val rank = when (operation) {
            "on" -> 0
            "off" -> 1
            "lock" -> 2
            "unlock" -> 3
            "open" -> 4
            "close" -> 5
            else -> 6
        }
        rank
    }.thenBy { it.id }
}
