package com.cwhateverc.metahome

/**
 * Maps a spoken phrase to one allow-listed action id.
 * Unknown or ambiguous phrases return null and must not be sent to the server.
 */
internal object PhraseNormalizer {
    fun isConfirmation(spoken: String): Boolean {
        val key = normalize(spoken)
        return key == "yes" || key == "confirm"
    }

    fun actionId(spoken: String, actions: List<HomeAction>): String? {
        val key = normalize(spoken)
        if (key.isEmpty()) return null
        val spokenCommand = commandKey(key)
        val matches = actions.filter { action ->
            action.phrases.any { phrase ->
                val saved = normalize(phrase)
                saved == key || (spokenCommand != null && spokenCommand == commandKey(saved))
            }
        }
        return matches.singleOrNull()?.id
    }

    /**
     * One saved phrase the person can say next.
     * A single matching device uses that device. Several matches, or none, use one stable example.
     */
    fun examplePhrase(spoken: String, actions: List<HomeAction>): String? {
        val usable = actions.filter { action -> action.phrases.any { it.isNotBlank() } }
        if (usable.isEmpty()) return null
        val command = commandKey(normalize(spoken))
        if (command != null) {
            val operation = command.substringBefore(' ')
            val name = command.substringAfter(' ')
            val related = usable.filter { action ->
                action.phrases.any { phrase ->
                    val saved = commandKey(normalize(phrase)) ?: return@any false
                    saved.substringBefore(' ') == operation && namesRelated(name, saved.substringAfter(' '))
                }
            }
            if (related.size == 1) return shortestPhrase(related[0])
        }
        return usable
            .flatMap { action -> action.phrases.filter { it.isNotBlank() }.map { action.id to it } }
            .minWith(compareBy({ it.second.length }, { it.second.lowercase() }, { it.first }))
            .second
    }

    private fun normalize(value: String): String =
        value.lowercase()
            .replace(Regex("\\p{P}+"), " ")
            .replace(Regex("\\s+"), " ")
            .trim()

    /**
     * On/off phrases for one saved name share a key, so "turn on kitchen",
     * "turn kitchen on", and "kitchen on" select the same allow-listed action.
     */
    private fun commandKey(normalized: String): String? {
        turnOperationThenName.matchEntire(normalized)?.let { match ->
            return key(match.groupValues[1], match.groupValues[2])
        }
        turnNameThenOperation.matchEntire(normalized)?.let { match ->
            return key(match.groupValues[2], match.groupValues[1])
        }
        nameThenOperation.matchEntire(normalized)?.let { match ->
            return key(match.groupValues[2], match.groupValues[1])
        }
        physicalThenName.matchEntire(normalized)?.let { match ->
            return key(match.groupValues[1], match.groupValues[2])
        }
        nameThenPhysical.matchEntire(normalized)?.let { match ->
            return key(match.groupValues[2], match.groupValues[1])
        }
        return null
    }

    private fun namesRelated(heard: String, saved: String): Boolean {
        if (heard == saved) return true
        if (heard.length < 3 || saved.length < 3) return false
        return heard.contains(saved) || saved.contains(heard)
    }

    private fun shortestPhrase(action: HomeAction): String =
        action.phrases.filter { it.isNotBlank() }.minWith(compareBy({ it.length }, { it.lowercase() }))

    private fun key(operation: String, name: String): String? {
        val trimmed = name.trim()
        if (trimmed.isEmpty()) return null
        return "$operation $trimmed"
    }

    private val turnOperationThenName = Regex("^turn (on|off) (?:the )?(.+)$")
    private val turnNameThenOperation = Regex("^turn (?:the )?(.+?) (on|off)$")
    private val nameThenOperation = Regex("^(?:the )?(.+?) (on|off)$")
    private val physicalThenName = Regex("^(lock|unlock|open|close) (?:the )?(.+)$")
    private val nameThenPhysical = Regex("^(?:the )?(.+?) (lock|unlock|open|close)$")
}
