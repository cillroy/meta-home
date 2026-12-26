package com.cwhateverc.metahome

import android.content.Context
import android.content.Intent
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import android.util.Log
import com.meta.wearable.dat.core.Wearables
import com.meta.wearable.dat.core.selectors.AutoDeviceSelector
import com.meta.wearable.dat.core.session.DeviceSession
import com.meta.wearable.dat.core.session.DeviceSessionState
import com.meta.wearable.dat.core.types.DeviceIdentifier
import com.meta.wearable.dat.core.types.Permission
import com.meta.wearable.dat.core.types.PermissionStatus
import com.meta.wearable.dat.core.types.RegistrationState
import com.meta.wearable.dat.core.voiceinvocations.VoiceInvocationsStream
import com.meta.wearable.dat.core.voiceinvocations.startVoiceInvocationsStream
import com.meta.wearable.dat.core.voiceinvocations.types.SessionState
import com.meta.wearable.dat.core.voiceinvocations.types.actions.LaunchApp
import com.meta.wearable.dat.speech.Speech
import com.meta.wearable.dat.speech.addSpeech
import com.meta.wearable.dat.speech.types.SpeechState
import com.meta.wearable.dat.speech.types.TranscriptionResult
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.util.Locale

/**
 * Glasses voice lifecycle for the process, including while the phone is locked
 * and the activity is not resumed. Speech starts only after a Hey Meta launch.
 */
internal class VoiceRuntime(private val app: MetaHomeApplication) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var started = false
    private var voiceInvocations: VoiceInvocationsStream? = null
    private var voiceInvocationsJob: Job? = null
    private val deviceMetadataJobs = mutableMapOf<DeviceIdentifier, Job>()
    private var session: DeviceSession? = null
    private var sessionJob: Job? = null
    private var speechCapability: Speech? = null
    private var speechJob: Job? = null
    private var permissionRequestPending = false
    private var executingVoiceCommand = false
    private var resumeListeningWhenSpeechStops = false
    private var resumeListeningAfterReply = false
    private var releaseAwakeAfterReply = false
    private var speechReachedStarted = false
    private var holdingAwake = false
    private var availableActions: List<HomeAction> = emptyList()
    private var actionsLoaded = false
    private var pendingPhrase: String? = null
    private var pendingReadyGreeting = false
    private var pendingConfirmation: PendingConfirmation? = null
    private var lastHeard = ""
    private var spoken: TextToSpeech? = null
    private var statusListener: ((String) -> Unit)? = null
    private var resultListener: ((String) -> Unit)? = null
    private var heardListener: ((String) -> Unit)? = null
    var microphonePermissionRequester: (() -> Unit)? = null

    fun attach(
        status: (String) -> Unit,
        result: (String) -> Unit,
        heard: (String) -> Unit,
        requestMicrophone: () -> Unit,
    ) {
        statusListener = status
        resultListener = result
        heardListener = heard
        microphonePermissionRequester = requestMicrophone
    }

    fun detach() {
        statusListener = null
        resultListener = null
        heardListener = null
        microphonePermissionRequester = null
    }

    fun start() {
        if (started || !app.datReady) return
        started = true
        ensureSpoken()
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            Wearables.registrationState.collect { state ->
                Log.i(VOICE_TAG, "runtime_registration_state=$state")
                if (state == RegistrationState.REGISTERED) {
                    maybeStartVoiceInvocations()
                } else if (
                    state == RegistrationState.UNREGISTERING ||
                    state == RegistrationState.UNAVAILABLE
                ) {
                    stopVoiceInvocations()
                }
            }
        }
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            Wearables.devices.collect { devices ->
                Log.i(VOICE_TAG, "runtime_wearable_device_count=${devices.size}")
                observeDeviceMetadata(devices)
                maybeStartVoiceInvocations()
            }
        }
        refreshCatalog()
    }

    fun onMicrophonePermissionGranted() {
        permissionRequestPending = false
        session?.let(::attachOrStartSpeech)
    }

    private fun ensureSpoken() {
        if (spoken != null) return
        spoken = TextToSpeech(app) { status ->
            if (status != TextToSpeech.SUCCESS) return@TextToSpeech
            spoken?.language = Locale.US
            spoken?.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
                override fun onStart(utteranceId: String?) = Unit
                override fun onDone(utteranceId: String?) = onSpokenReplyFinished(utteranceId)
                override fun onError(utteranceId: String?) = onSpokenReplyFinished(utteranceId)
            })
        }
    }

    private fun observeDeviceMetadata(devices: Set<DeviceIdentifier>) {
        deviceMetadataJobs.keys
            .filterNot(devices::contains)
            .forEach { deviceId -> deviceMetadataJobs.remove(deviceId)?.cancel() }
        devices.forEach { deviceId ->
            if (deviceId in deviceMetadataJobs) return@forEach
            val metadataFlow = Wearables.devicesMetadata[deviceId] ?: return@forEach
            deviceMetadataJobs[deviceId] = scope.launch(start = CoroutineStart.UNDISPATCHED) {
                metadataFlow.collect { metadata ->
                    Log.i(VOICE_TAG, "wearable_link_state=${metadata.linkState}")
                }
            }
        }
    }

    private fun maybeStartVoiceInvocations() {
        if (
            Wearables.registrationState.value == RegistrationState.REGISTERED &&
            Wearables.devices.value.isNotEmpty()
        ) {
            startVoiceInvocations()
        }
    }

    private fun startVoiceInvocations() {
        if (voiceInvocations != null) return
        Log.i(VOICE_TAG, "voice_stream_create_requested")
        val stream = Wearables.startVoiceInvocationsStream(AutoDeviceSelector())
        voiceInvocations = stream
        voiceInvocationsJob = scope.launch {
            launch(start = CoroutineStart.UNDISPATCHED) {
                stream.state.collect { state ->
                    Log.i(VOICE_TAG, "voice_stream_state=$state")
                }
            }
            launch(start = CoroutineStart.UNDISPATCHED) {
                stream.errors.collect { error ->
                    Log.e(VOICE_TAG, "voice_stream_error=${error.description}")
                    showStatus(app.getString(R.string.wearable_error, error.description))
                }
            }
            launch(start = CoroutineStart.UNDISPATCHED) {
                stream.invocations.collect { invocation ->
                    when (invocation) {
                        is LaunchApp -> {
                            Log.i(VOICE_TAG, "launch_app_invocation_received")
                            holdAwake(true)
                            val acknowledged = invocation.responseHandle.sendSuccess(null)
                            Log.i(VOICE_TAG, "launch_app_invocation_acknowledged=$acknowledged")
                            if (acknowledged) {
                                pendingReadyGreeting = GreetingPreference.enabled(app)
                                startSpeechSession()
                            } else {
                                holdAwake(false)
                                showStatus(app.getString(R.string.wearable_not_connected))
                            }
                        }
                    }
                }
            }
        }
    }

    private fun stopVoiceInvocations() {
        Log.i(VOICE_TAG, "voice_stream_closed")
        voiceInvocationsJob?.cancel()
        voiceInvocationsJob = null
        voiceInvocations?.close()
        voiceInvocations = null
        holdAwake(false)
    }

    private fun startSpeechSession() {
        Log.i(VOICE_TAG, "device_session_start_requested")
        val currentSession = session
        if (currentSession != null) {
            when (currentSession.state.value) {
                DeviceSessionState.PAUSED -> currentSession.resume()
                DeviceSessionState.STARTED -> {
                    val currentSpeech = speechCapability
                    if (currentSpeech == null) {
                        requestMicrophonePermission(currentSession)
                    } else {
                        startListeningOrGreet(currentSpeech)
                    }
                }
                DeviceSessionState.STOPPED -> {
                    session = null
                    speechCapability = null
                    speechJob?.cancel()
                    sessionJob?.cancel()
                    sessionJob = null
                }
                else -> return
            }
            if (session != null) return
        }

        showStatus(app.getString(R.string.wearable_session_starting))
        Wearables.createSession(AutoDeviceSelector())
            .onSuccess { newSession ->
                session = newSession
                speechReachedStarted = false
                sessionJob = scope.launch {
                    launch(start = CoroutineStart.UNDISPATCHED) {
                        newSession.errors.collect { error ->
                            Log.e(VOICE_TAG, "device_session_error=${error.description}")
                            showStatus(app.getString(R.string.wearable_error, error.description))
                        }
                    }
                    newSession.state.collect { state ->
                        Log.i(VOICE_TAG, "device_session_state=$state")
                        when (state) {
                            DeviceSessionState.STARTED -> requestMicrophonePermission(newSession)
                            DeviceSessionState.PAUSED -> {
                                speechCapability?.stop()
                                showStatus(app.getString(R.string.wearable_paused))
                            }
                            DeviceSessionState.STOPPED -> {
                                if (session === newSession) {
                                    speechJob?.cancel()
                                    speechJob = null
                                    speechCapability = null
                                    session = null
                                    sessionJob?.cancel()
                                    sessionJob = null
                                    holdAwake(false)
                                }
                            }
                            else -> Unit
                        }
                    }
                }
                newSession.start()
            }
            .onFailure { error, _ ->
                Log.e(VOICE_TAG, "device_session_create_failed=${error.description}")
                showStatus(app.getString(R.string.wearable_error, error.description))
                holdAwake(false)
            }
    }

    private fun requestMicrophonePermission(activeSession: DeviceSession) {
        if (session !== activeSession || permissionRequestPending) return
        scope.launch {
            Wearables.checkPermissionStatus(Permission.MICROPHONE)
                .onSuccess { status ->
                    if (session !== activeSession) return@onSuccess
                    Log.i(VOICE_TAG, "microphone_permission=$status")
                    if (status == PermissionStatus.Granted) {
                        attachOrStartSpeech(activeSession)
                    } else {
                        val ask = microphonePermissionRequester
                        if (ask == null) {
                            Log.w(VOICE_TAG, "microphone_permission_needs_unlock")
                            report(app.getString(R.string.wearable_permission_denied))
                            holdAwake(false)
                        } else {
                            permissionRequestPending = true
                            ask()
                        }
                    }
                }
                .onFailure { error, _ ->
                    Log.e(VOICE_TAG, "microphone_permission_check_failed=${error.description}")
                    showStatus(app.getString(R.string.wearable_error, error.description))
                    holdAwake(false)
                }
        }
    }

    private fun attachOrStartSpeech(activeSession: DeviceSession) {
        if (session !== activeSession) return
        val currentSpeech = speechCapability
        if (currentSpeech != null) {
            startListeningOrGreet(currentSpeech)
            return
        }
        activeSession.addSpeech()
            .onSuccess { newSpeech ->
                speechCapability = newSpeech
                speechReachedStarted = false
                speechJob = scope.launch {
                    launch(start = CoroutineStart.UNDISPATCHED) {
                        newSpeech.state.collect { state ->
                            Log.i(VOICE_TAG, "speech_state=$state")
                            when (state) {
                                SpeechState.STARTED -> {
                                    speechReachedStarted = true
                                    if (pendingReadyGreeting) {
                                        startListeningOrGreet(newSpeech)
                                    } else if (!executingVoiceCommand) {
                                        showStatus(app.getString(R.string.wearable_listening))
                                    }
                                }
                                SpeechState.STOPPED -> {
                                    if (resumeListeningWhenSpeechStops) {
                                        resumeListeningWhenSpeechStops = false
                                        startSpeech(newSpeech)
                                    } else if (
                                        speechReachedStarted &&
                                        !executingVoiceCommand &&
                                        !resumeListeningAfterReply &&
                                        !releaseAwakeAfterReply
                                    ) {
                                        holdAwake(false)
                                    }
                                }
                                else -> Unit
                            }
                        }
                    }
                    launch(start = CoroutineStart.UNDISPATCHED) {
                        newSpeech.errors.collect { error ->
                            if (error != null) {
                                Log.e(VOICE_TAG, "speech_error=${error.description}")
                                showStatus(app.getString(R.string.wearable_error, error.description))
                            }
                        }
                    }
                    launch(start = CoroutineStart.UNDISPATCHED) {
                        var ignoreInitialValue = true
                        var handledFinal: TranscriptionResult? = null
                        newSpeech.transcriptions.collect { transcription ->
                            if (ignoreInitialValue) {
                                ignoreInitialValue = false
                            } else if (
                                transcription?.isFinal == true &&
                                transcription !== handledFinal &&
                                !executingVoiceCommand
                            ) {
                                handledFinal = transcription
                                Log.i(VOICE_TAG, "final_transcription_received")
                                executingVoiceCommand = true
                                showStatus(app.getString(R.string.wearable_evaluating))
                                newSpeech.stop()
                                runPhrase(transcription.text)
                            }
                        }
                    }
                }
                startListeningOrGreet(newSpeech)
            }
            .onFailure { error, _ ->
                Log.e(VOICE_TAG, "speech_attach_failed=${error.description}")
                showStatus(app.getString(R.string.wearable_error, error.description))
                holdAwake(false)
            }
    }

    private fun startListeningOrGreet(capability: Speech) {
        if (pendingReadyGreeting) {
            if (capability.state.value != SpeechState.STARTED) {
                startSpeech(capability)
                return
            }
            resumeListeningAfterReply = true
            capability.stop()
            beginReadyGreeting()
            return
        }
        if (capability.state.value == SpeechState.STOPPED) startSpeech(capability)
    }

    private fun beginReadyGreeting() {
        pendingReadyGreeting = false
        Log.i(VOICE_TAG, "ready_greeting_requested")
        showStatus(app.getString(R.string.wearable_listening))
        ensureSpoken()
        resumeListeningAfterReply = true
        releaseAwakeAfterReply = false
        val queued = spoken?.speak(
            app.getString(R.string.wearable_ready),
            TextToSpeech.QUEUE_FLUSH,
            null,
            "meta-home-runtime",
        )
        if (queued != TextToSpeech.SUCCESS) {
            resumeListeningAfterReply = false
            continueListening()
        }
    }

    private fun startSpeech(capability: Speech) {
        Log.i(VOICE_TAG, "speech_start_requested")
        capability.start()
            .onFailure { error, _ ->
                Log.e(VOICE_TAG, "speech_start_failed=${error.description}")
                showStatus(app.getString(R.string.wearable_error, error.description))
                holdAwake(false)
            }
    }

    private fun continueListening() {
        val capability = speechCapability ?: return
        Log.i(VOICE_TAG, "listening_resume_requested")
        if (capability.state.value == SpeechState.STOPPED) {
            startSpeech(capability)
            return
        }
        resumeListeningWhenSpeechStops = true
    }

    private fun onSpokenReplyFinished(utteranceId: String?) {
        if (utteranceId != "meta-home-runtime") return
        if (resumeListeningAfterReply) {
            resumeListeningAfterReply = false
            scope.launch { continueListening() }
            return
        }
        if (releaseAwakeAfterReply) {
            releaseAwakeAfterReply = false
            scope.launch { holdAwake(false) }
        }
    }

    private fun refreshCatalog() {
        val connection = CredentialStore(app).read() ?: return
        val api = MetaHomeApi(connection.baseUrl, connection.clientId, connection.clientSecret)
        scope.launch {
            val actions = withContext(Dispatchers.IO) { runCatching { api.actions() }.getOrNull() }
            val loaded = actions as? CallResult.Actions
            actionsLoaded = loaded != null
            if (loaded != null) availableActions = loaded.actions
            deliverPendingPhrase(loaded != null)
        }
    }

    private fun deliverPendingPhrase(actionsAvailable: Boolean) {
        val pending = pendingPhrase ?: return
        pendingPhrase = null
        if (!actionsAvailable) {
            executingVoiceCommand = false
            report("Can't reach Meta Home", resumeListening = true, command = true)
            return
        }
        runPhrase(pending)
    }

    private fun runPhrase(spokenText: String) {
        if (app.commandsBlocked) {
            executingVoiceCommand = false
            Log.i(VOICE_TAG, "phrase_ignored; play_update_blocking")
            report(app.getString(R.string.play_update_wait), command = false)
            return
        }
        val heard = spokenText.trim()
        lastHeard = heard
        heardListener?.invoke(heard)
        val pending = pendingConfirmation
        if (pending != null &&
            PhraseNormalizer.isConfirmation(heard) &&
            android.os.SystemClock.elapsedRealtime() <= pending.expiresAt
        ) {
            pendingConfirmation = null
            execute(pending.actionId, heard, pending.confirmationId)
            return
        }
        pendingConfirmation = null
        if (!actionsLoaded) {
            pendingPhrase = heard
            showStatus(app.getString(R.string.wearable_evaluating))
            refreshCatalog()
            return
        }
        val actionId = PhraseNormalizer.actionId(heard, availableActions)
        if (actionId == null) {
            val phraseCount = availableActions.sumOf { it.phrases.size }
            Log.w(VOICE_TAG, "phrase_action_match=false; loaded_actions=${availableActions.size}; loaded_phrases=$phraseCount")
            executingVoiceCommand = false
            report(missedCommandReply(heard), resumeListening = true, command = true)
            return
        }
        Log.i(VOICE_TAG, "phrase_action_match=true")
        execute(actionId, heard)
    }

    private fun execute(actionId: String, spokenText: String, confirmationId: String? = null) {
        val connection = CredentialStore(app).read() ?: run {
                Log.w(VOICE_TAG, "action_rejected; reason=no_server_connection")
            executingVoiceCommand = false
            report("Set up the Meta Home connection first", command = true)
            return
        }
        val savedEchoId = app.getSharedPreferences("meta_home", Context.MODE_PRIVATE)
            .getString("selected_echo_id", null)
        val api = MetaHomeApi(connection.baseUrl, connection.clientId, connection.clientSecret)
        speakProgress(app.getString(R.string.wearable_sending))
        scope.launch {
            val devices = withContext(Dispatchers.IO) { runCatching { api.devices() }.getOrNull() }
            val inventory = devices as? CallResult.Devices
            val online = inventory?.devices.orEmpty().filter { it.online }
            val device = EchoTarget.choose(online, savedEchoId, inventory?.defaultDeviceId)
            if (device == null) {
                Log.w(VOICE_TAG, "action_rejected; reason=no_online_echo")
                executingVoiceCommand = false
                report(app.getString(R.string.echo_device_required), command = true)
                return@launch
            }
            Log.i(
                VOICE_TAG,
                "action_execute actionId=$actionId confirmed=${confirmationId != null} echo=${device.name}",
            )
            val result = withContext(Dispatchers.IO) {
                runCatching { api.execute(actionId, device.id, confirmationId) }
                    .getOrElse { CallResult.Rejected("Can't reach Meta Home") }
            }
            when (result) {
                is CallResult.Accepted -> {
                    Log.i(VOICE_TAG, "action_result=accepted actionId=$actionId")
                    executingVoiceCommand = false
                    report(app.getString(R.string.wearable_done, result.message.ifBlank { spokenText }), command = true)
                }
                is CallResult.NeedsConfirmation -> {
                    Log.i(VOICE_TAG, "action_result=confirmation_required actionId=$actionId")
                    pendingConfirmation = PendingConfirmation(
                        actionId,
                        result.confirmationId,
                        android.os.SystemClock.elapsedRealtime() + 30_000,
                    )
                    executingVoiceCommand = false
                    report(result.spoken, resumeListening = true, command = true)
                }
                is CallResult.Rejected -> {
                    Log.w(VOICE_TAG, "action_result=rejected actionId=$actionId")
                    executingVoiceCommand = false
                    report(result.spoken, command = true)
                }
                else -> {
                    Log.w(VOICE_TAG, "action_result=unexpected actionId=$actionId")
                    executingVoiceCommand = false
                    report("Can't reach Meta Home", command = true)
                }
            }
        }
    }

    private fun missedCommandReply(heard: String): String {
        val suggestion = PhraseNormalizer.examplePhrase(heard, availableActions)
        if (suggestion == null) {
            val shown = heard.ifEmpty { app.getString(R.string.wearable_heard_empty) }
            return app.getString(R.string.wearable_not_understood_heard, shown)
        }
        if (heard.isEmpty()) return app.getString(R.string.wearable_not_understood_try_only, suggestion)
        return app.getString(R.string.wearable_not_understood_try, heard, suggestion)
    }

    private fun speakProgress(text: String) {
        showStatus(text)
        ensureSpoken()
        spoken?.speak(text, TextToSpeech.QUEUE_FLUSH, null, "meta-home-progress")
    }

    private fun report(text: String, resumeListening: Boolean = false, command: Boolean = false) {
        if (command) CommandLog.append(app, lastHeard, text)
        resultListener?.invoke(text)
        if (command) {
            val listening = resumeListening || speechCapability?.state?.value == SpeechState.STARTED
            val session = if (listening) R.string.wearable_listening else R.string.wearable_registered
            showStatus(app.getString(session))
        } else {
            showStatus(text)
        }
        ensureSpoken()
        val queued = spoken?.speak(text, TextToSpeech.QUEUE_FLUSH, null, "meta-home-runtime")
        if (resumeListening) {
            releaseAwakeAfterReply = false
            if (queued == TextToSpeech.SUCCESS) {
                resumeListeningAfterReply = true
            } else {
                continueListening()
            }
            return
        }
        resumeListeningAfterReply = false
        if (queued == TextToSpeech.SUCCESS) {
            releaseAwakeAfterReply = true
        } else {
            holdAwake(false)
        }
    }

    private fun showStatus(message: String) {
        statusListener?.invoke(message)
    }

    private fun holdAwake(active: Boolean) {
        if (active == holdingAwake) return
        holdingAwake = active
        val intent = Intent(app, VoiceCommandService::class.java)
        if (!active) {
            app.stopService(intent)
            return
        }
        try {
            androidx.core.content.ContextCompat.startForegroundService(app, intent)
            Log.i(VOICE_TAG, "voice_service_started")
        } catch (error: RuntimeException) {
            holdingAwake = false
            Log.e(VOICE_TAG, "voice_service_start_failed=${error.javaClass.simpleName}")
        }
    }

    private companion object {
        const val VOICE_TAG = "MetaHomeVoice"
    }
}
