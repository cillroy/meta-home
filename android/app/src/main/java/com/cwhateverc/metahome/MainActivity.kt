package com.cwhateverc.metahome

import android.Manifest
import android.content.Intent
import android.content.res.ColorStateList
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.graphics.Rect
import android.util.TypedValue
import android.view.MotionEvent
import android.view.View
import android.widget.AdapterView
import android.widget.ArrayAdapter
import android.speech.tts.TextToSpeech
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.ImageView
import android.widget.TextView
import com.google.android.material.button.MaterialButton
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.lifecycle.lifecycleScope
import com.cwhateverc.metahome.databinding.ActivityMainBinding
import com.google.android.material.color.MaterialColors
import com.google.android.play.core.appupdate.AppUpdateInfo
import com.google.android.play.core.appupdate.AppUpdateManagerFactory
import com.google.android.play.core.appupdate.AppUpdateOptions
import com.google.android.play.core.install.InstallStateUpdatedListener
import com.google.android.play.core.install.model.AppUpdateType
import com.google.android.play.core.install.model.InstallStatus
import com.google.android.play.core.install.model.UpdateAvailability
import com.meta.wearable.dat.core.Wearables
import com.meta.wearable.dat.core.types.Permission
import com.meta.wearable.dat.core.types.PermissionStatus
import com.meta.wearable.dat.core.types.RegistrationState
import com.meta.wearable.dat.core.voiceinvocations.isVoiceInvocationsIntent
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.text.DateFormat
import java.util.Date
import java.util.Locale

class MainActivity : AppCompatActivity() {
    private companion object {
        const val VOICE_TAG = "MetaHomeVoice"
    }

    private lateinit var binding: ActivityMainBinding
    private var speech: TextToSpeech? = null
    private var askedForConnection = false
    private var permissionRequestPending = false
    private var executingVoiceCommand = false
    private var queuedExecute: QueuedExecute? = null
    private var updatingEchoDevices = false
    private var userPickingEcho = false
    private var composerExpanded = false
    private var lastSeenHistoryAt = 0L
    private var scrollToLatestCommand = false
    private var availableActions: List<HomeAction> = emptyList()
    private var actionsLoaded = false
    private var pendingPhrase: String? = null
    private var pendingConfirmation: PendingConfirmation? = null
    private var wearablesObservationStarted = false
    private var lastHeard = ""
    private val appUpdateManager by lazy { AppUpdateManagerFactory.create(this) }
    private var playUpdatePhase = PlayUpdatePhase.HIDDEN
    private var playUpdateWorking = false
    private var completingPlayUpdate = false
    private var lastPlayUpdateComment = -1
    private val playUpdateComments = Handler(Looper.getMainLooper())
    private val rotatePlayUpdateComment = object : Runnable {
        override fun run() {
            showNextPlayUpdateComment()
            playUpdateComments.postDelayed(this, PlayUpdate.COMMENT_INTERVAL_MS)
        }
    }
    private val playUpdateBack = object : OnBackPressedCallback(false) {
        override fun handleOnBackPressed() = Unit
    }
    private val playUpdateListener = InstallStateUpdatedListener { state ->
        when (state.installStatus()) {
            InstallStatus.PENDING,
            InstallStatus.DOWNLOADING,
            InstallStatus.INSTALLING,
            -> {
                playUpdateWorking = true
                applyPlayUpdatePhase(PlayUpdatePhase.WORKING)
            }
            InstallStatus.DOWNLOADED,
            InstallStatus.INSTALLED,
            -> showPlayUpdate()
            InstallStatus.FAILED,
            InstallStatus.CANCELED,
            -> {
                playUpdateWorking = false
                completingPlayUpdate = false
                showPlayUpdate()
            }
        }
    }
    private val allDevicesLauncher = registerForActivityResult(
        ActivityResultContracts.StartActivityForResult(),
    ) { result ->
        if (actionsLoaded) renderHomeActions()
        val actionId = result.data?.getStringExtra(AllDevicesActivity.EXTRA_ACTION_ID) ?: return@registerForActivityResult
        val action = availableActions.firstOrNull { it.id == actionId } ?: return@registerForActivityResult
        if (!PlayUpdate.blocksApp(playUpdatePhase)) {
            lastHeard = action.description
            execute(action.id, action.description, usePending = true)
        }
    }
    private val playUpdateLauncher = registerForActivityResult(
        ActivityResultContracts.StartIntentSenderForResult(),
    ) { result ->
        if (result.resultCode == RESULT_OK) {
            playUpdateWorking = true
            applyPlayUpdatePhase(PlayUpdatePhase.WORKING)
        } else {
            playUpdateWorking = false
        }
        showPlayUpdate()
    }
    private val bluetoothPermission = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        Log.i(VOICE_TAG, "bluetooth_connect_permission_result=$granted")
        if (granted) {
            val app = application as MetaHomeApplication
            app.ensureDatInitialized()
            startWearablesObservation()
            handleWearablesIntent(intent)
        } else {
            showBluetoothPermissionDenied()
        }
    }
    private val microphonePermission = registerForActivityResult(Wearables.RequestPermissionContract()) { result ->
        permissionRequestPending = false
        val status = result.getOrDefault(PermissionStatus.Denied)
        Log.i(VOICE_TAG, "microphone_permission_result=$status")
        if (status == PermissionStatus.Granted) {
            (application as MetaHomeApplication).voice.onMicrophonePermissionGranted()
        } else {
            showWearableStatus(getString(R.string.wearable_permission_denied))
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Log.i(
            VOICE_TAG,
            "activity_created; voice_invocation=${intent?.let(::isVoiceInvocationsIntent) == true}"
        )
        prepareMetaHomeWindow()
        binding = ActivityMainBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.mainContent.applySystemBarInsets()
        onBackPressedDispatcher.addCallback(this, playUpdateBack)
        bindHeaderCollapse()

        val app = application as MetaHomeApplication
        if (app.needsBluetoothPermission()) {
            requestBluetoothPermission()
        } else {
            startWearablesObservation()
            handleWearablesIntent(intent)
        }

        speech = TextToSpeech(this) { status ->
            if (status == TextToSpeech.SUCCESS) {
                speech?.language = Locale.US
            }
        }
        binding.settings.setOnClickListener { openSettings() }
        binding.seeAllDevices.setOnClickListener { openAllDevices() }
        binding.jumpCommands.setOnClickListener { jumpToCommands() }
        binding.jumpRecent.setOnClickListener { scrollHistoryIntoView() }
        binding.serverStatus.setOnClickListener { openSettings(showService = true) }
        binding.serviceAlert.setOnClickListener { openSettings(showService = true) }
        binding.echoDevice.setOnTouchListener { _, _ ->
            userPickingEcho = true
            false
        }
        binding.echoDevice.onItemSelectedListener = object : AdapterView.OnItemSelectedListener {
            override fun onItemSelected(parent: AdapterView<*>?, view: android.view.View?, position: Int, id: Long) {
                if (updatingEchoDevices || !userPickingEcho) return
                userPickingEcho = false
                val device = parent?.getItemAtPosition(position) as? EchoDevice ?: return
                val selected = binding.echoDevice.selectedItem as? EchoDevice ?: return
                if (selected.id != device.id) return
                getSharedPreferences("meta_home", MODE_PRIVATE)
                    .edit()
                    .putString("selected_echo_id", device.id)
                    .apply()
            }

            override fun onNothingSelected(parent: AdapterView<*>?) = Unit
        }
        lastSeenHistoryAt = CommandLog.entries(this).firstOrNull()?.at ?: 0L
        binding.collapsedSend.setOnClickListener { expandComposer() }
        binding.run.setOnClickListener { sendTypedPhrase() }
        binding.phrase.setOnEditorActionListener { _, actionId, _ ->
            if (actionId != EditorInfo.IME_ACTION_DONE) return@setOnEditorActionListener false
            sendTypedPhrase()
            true
        }
        binding.playUpdateButton.setOnClickListener { startPlayUpdate() }
        showCommandHistory()
        binding.connectWearables.setOnClickListener {
            val app = application as MetaHomeApplication
            if (app.needsBluetoothPermission()) {
                requestBluetoothPermission()
            } else if (!app.datReady) {
                showWearableStatus(app.datInitializationError ?: getString(R.string.wearable_not_connected))
            } else {
                Log.i(VOICE_TAG, "registration_request_started")
                Wearables.startRegistration(this)
            }
        }
    }

    override fun onStart() {
        super.onStart()
        appUpdateManager.registerListener(playUpdateListener)
        showCommandHistory()
        (application as MetaHomeApplication).voice.attach(
            status = ::showWearableStatus,
            result = {
                onGlassesCommandLogged()
            },
            heard = { clearPhraseField() },
            requestMicrophone = {
                permissionRequestPending = true
                microphonePermission.launch(Permission.MICROPHONE)
            },
        )
    }

    override fun onStop() {
        stopPlayUpdateComments()
        appUpdateManager.unregisterListener(playUpdateListener)
        (application as MetaHomeApplication).voice.detach()
        super.onStop()
    }

    override fun onResume() {
        super.onResume()
        val app = application as MetaHomeApplication
        if (!wearablesObservationStarted && !app.needsBluetoothPermission()) {
            app.ensureDatInitialized()
            if (app.datReady) {
                startWearablesObservation()
                handleWearablesIntent(intent)
            }
        }
        refresh()
        showPlayUpdate()
        leaveLockedVoiceLaunch()
        maybeScrollToNewHistory()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        Log.i(
            VOICE_TAG,
            "activity_new_intent; voice_invocation=${isVoiceInvocationsIntent(intent)}"
        )
        handleWearablesIntent(intent)
    }

    private fun leaveLockedVoiceLaunch() {
        val voiceLaunch = intent?.let(::isVoiceInvocationsIntent) == true
        val locked = getSystemService(android.app.KeyguardManager::class.java)?.isKeyguardLocked == true
        if (!voiceLaunch || !locked) return
        Log.i(VOICE_TAG, "voice_launch_left_on_lock_screen")
        moveTaskToBack(true)
    }

    override fun dispatchTouchEvent(ev: MotionEvent): Boolean {
        if (PlayUpdate.blocksApp(playUpdatePhase)) {
            return super.dispatchTouchEvent(ev)
        }
        if (ev.action == MotionEvent.ACTION_DOWN && composerExpanded && ::binding.isInitialized) {
            if (!touchInside(binding.composerSection, ev)) {
                if (userPickingEcho) {
                    userPickingEcho = false
                } else {
                    collapseComposer()
                }
            }
        }
        return super.dispatchTouchEvent(ev)
    }

    override fun onDestroy() {
        stopPlayUpdateComments()
        speech?.shutdown()
        super.onDestroy()
    }

    private fun handleWearablesIntent(intent: Intent?) {
        val app = application as MetaHomeApplication
        if (!app.datReady || intent == null) {
            Log.w(VOICE_TAG, "wearables_intent_skipped; dat_ready=${app.datReady}; has_intent=${intent != null}")
            return
        }

        Wearables.handleIntent(intent) { request ->
            Log.i(VOICE_TAG, "registration_request_received")
            request.continueRegistration(this)
                .onFailure { error, _ ->
                    Log.e(VOICE_TAG, "registration_callback_failed: ${error.description}")
                    showWearableError(error.description)
                }
        }.onFailure { error, _ ->
            Log.e(VOICE_TAG, "handle_intent_failed: ${error.description}")
            showWearableError(error.description)
        }

        if (isVoiceInvocationsIntent(intent)) {
            Log.i(VOICE_TAG, "voice_invocation_intent_received")
        }
    }

    private fun requestBluetoothPermission() {
        Log.i(VOICE_TAG, "bluetooth_connect_permission_request")
        showWearableStatus(getString(R.string.wearable_bluetooth_permission))
        showConnectAction(R.string.wearable_bluetooth_permission_button)
        bluetoothPermission.launch(Manifest.permission.BLUETOOTH_CONNECT)
    }

    private fun showBluetoothPermissionDenied() {
        showWearableStatus(getString(R.string.wearable_bluetooth_permission_denied))
        showConnectAction(R.string.wearable_bluetooth_permission_button)
    }

    private fun startWearablesObservation() {
        if (wearablesObservationStarted) return
        val app = application as MetaHomeApplication
        if (!app.datReady) {
            showWearableStatus(app.datInitializationError ?: getString(R.string.wearable_not_connected))
            hideConnectAction()
            return
        }
        wearablesObservationStarted = true
        Log.i(VOICE_TAG, "dat_dev_mode=${Wearables.isDevMode}")
        onRegistrationState(Wearables.registrationState.value)
        lifecycleScope.launch(start = CoroutineStart.UNDISPATCHED) {
            Wearables.registrationState.collect(::onRegistrationState)
        }
        lifecycleScope.launch(start = CoroutineStart.UNDISPATCHED) {
            Wearables.devices.collect { devices ->
                Log.i(VOICE_TAG, "wearable_device_count=${devices.size}")
            }
        }
        lifecycleScope.launch(start = CoroutineStart.UNDISPATCHED) {
            Wearables.registrationErrorStream.collect { error ->
                Log.e(VOICE_TAG, "registration_error=${error.description}")
                showWearableError(error.description)
            }
        }
    }

    private fun onRegistrationState(state: RegistrationState) {
        Log.i(VOICE_TAG, "registration_state=$state")
        when (state) {
            RegistrationState.AVAILABLE -> {
                showConnectAction(R.string.connect_glasses)
                showWearableStatus(getString(R.string.wearable_registration_available))
            }
            RegistrationState.REGISTERING -> {
                hideConnectAction()
                showWearableStatus(getString(R.string.wearable_registering))
            }
            RegistrationState.REGISTERED -> {
                hideConnectAction()
                showWearableStatus(getString(R.string.wearable_registered))
            }
            RegistrationState.UNREGISTERING -> {
                hideConnectAction()
                showWearableStatus(getString(R.string.wearable_registering))
            }
            RegistrationState.UNAVAILABLE -> {
                showConnectAction(R.string.wearable_unavailable_button)
                showWearableStatus(getString(R.string.wearable_registration_unavailable))
            }
        }
    }

    private fun showConnectAction(label: Int) {
        binding.connectWearables.visibility = View.VISIBLE
        binding.connectWearables.isEnabled = true
        binding.connectWearables.setText(label)
    }

    private fun hideConnectAction() {
        binding.connectWearables.visibility = View.GONE
        binding.connectWearables.isEnabled = false
    }

    private fun showWearableError(message: String) {
        showWearableStatus(getString(R.string.wearable_error, message))
    }

    private fun showWearableStatus(message: String) {
        if (::binding.isInitialized) binding.wearableStatus.text = message
    }

    private fun refresh() {
        val connection = CredentialStore(this).read()
        if (connection == null) {
            showServerStatus(getString(R.string.status_needs_connection), false)
            if (!askedForConnection) {
                askedForConnection = true
                openSettings(showService = true)
            }
            deliverPendingPhrase(false)
            return
        }
        askedForConnection = false
        showServerStatus(getString(R.string.status_checking), true)
        val api = MetaHomeApi(connection.baseUrl, connection.clientId, connection.clientSecret)
        lifecycleScope.launch {
            val health = withContext(Dispatchers.IO) { runCatching { api.health() }.getOrNull() }
            val actions = withContext(Dispatchers.IO) { runCatching { api.actions() }.getOrNull() }
            val devices = withContext(Dispatchers.IO) {
                runCatching { api.devices() }.getOrElse { CallResult.Rejected("Can't reach Meta Home") }
            }
            val loaded = actions as? CallResult.Actions
            val failure = when {
                loaded != null && health is CallResult.Ready -> null
                health is CallResult.Rejected -> health.spoken
                actions is CallResult.Rejected -> actions.spoken
                else -> "Can't reach Meta Home"
            }
            val serverText = when (health) {
                is CallResult.Ready -> {
                    val version = health.version.trim()
                    if (version.isEmpty()) getString(R.string.server_ready) else getString(R.string.server_version, version)
                }
                is CallResult.Rejected -> health.spoken
                else -> failure ?: getString(R.string.status_checking)
            }
            showServerStatus(serverText, health is CallResult.Ready)
            updateEchoDevices(devices)
            showActions(loaded, failure)
            deliverPendingPhrase(loaded != null)
            if (failure != null && !PlayUpdate.blocksApp(playUpdatePhase)) {
                speech?.speak(failure, TextToSpeech.QUEUE_FLUSH, null, "meta-home")
            }
        }
    }

    private fun showActions(result: CallResult.Actions?, failure: String?) {
        binding.actions.removeAllViews()
        actionsLoaded = result != null
        if (result == null) {
            availableActions = emptyList()
            binding.actionsHelp.visibility = View.GONE
            binding.actions.addView(TextView(this).apply {
                text = failure ?: "Can't reach Meta Home"
                setTextAppearance(R.style.TextAppearance_MetaHome_BodyLarge)
                setTextColor(MaterialColors.getColor(this, androidx.appcompat.R.attr.colorError))
                setPadding(0, (8 * resources.displayMetrics.density).toInt(), 0, 0)
            })
            applyHeaderCollapse(binding.contentScroll.scrollY)
            return
        }
        availableActions = result.actions
        renderHomeActions()
        showCommandHistory()
    }

    private fun renderHomeActions() {
        binding.actions.removeAllViews()
        val pinned = ActionViewPreference.pinnedIds(this)
        binding.actionsHelp.visibility = if (pinned.isEmpty()) View.VISIBLE else View.GONE
        ActionBoard.homeGroups(availableActions, pinned).forEach { group ->
            binding.actions.addView(layoutInflater.inflate(R.layout.item_device_header, binding.actions, false).apply {
                findViewById<TextView>(R.id.deviceHeader).text = group.label
            })
            group.actions.forEach { action ->
                val row = layoutInflater.inflate(R.layout.item_action, binding.actions, false)
                row.findViewById<ImageView>(R.id.actionIcon)
                    .setImageResource(CommandIcons.drawableForAction(action.id))
                row.findViewById<TextView>(R.id.actionTitle).text = action.description
                val hint = action.phrases.filter { it.isNotBlank() }.minByOrNull { it.length }
                val hintView = row.findViewById<TextView>(R.id.actionHint)
                if (hint.isNullOrBlank()) {
                    hintView.visibility = View.GONE
                } else {
                    hintView.text = hint
                }
                row.setOnClickListener {
                    if (!PlayUpdate.blocksApp(playUpdatePhase)) {
                        lastHeard = action.description
                        execute(action.id, action.description, usePending = true)
                    }
                }
                binding.actions.addView(row)
            }
        }
        applyHeaderCollapse(binding.contentScroll.scrollY)
    }

    private fun openAllDevices() {
        if (PlayUpdate.blocksApp(playUpdatePhase)) return
        allDevicesLauncher.launch(Intent(this, AllDevicesActivity::class.java))
    }

    private fun bindHeaderCollapse() {
        applyHeaderCollapse(binding.contentScroll.scrollY)
        binding.contentScroll.setOnScrollChangeListener { _, _, scrollY, _, _ ->
            applyHeaderCollapse(scrollY)
        }
    }

    private fun applyHeaderCollapse(scrollY: Int) {
        val density = resources.displayMetrics.density
        val progress = HeaderCollapse.progress(scrollY, HeaderCollapse.COLLAPSE_DISTANCE_DP * density)
        binding.homeTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, HeaderCollapse.titleSizeSp(progress))
        val iconSize = (HeaderCollapse.iconSizeDp(progress) * density).toInt()
        binding.homeIcon.layoutParams = binding.homeIcon.layoutParams.apply {
            width = iconSize
            height = iconSize
        }
        binding.homeHeader.setPadding(
            binding.homeHeader.paddingLeft,
            (HeaderCollapse.paddingTopDp(progress) * density).toInt(),
            binding.homeHeader.paddingRight,
            (HeaderCollapse.paddingBottomDp(progress) * density).toInt(),
        )
        binding.homeHeader.elevation = if (progress > 0f) 6f * density else 0f
        if (HeaderCollapse.solidBackground(progress)) {
            binding.homeHeader.setBackgroundResource(R.drawable.bg_header)
            binding.sectionJump.setBackgroundResource(R.drawable.bg_header)
        } else {
            binding.homeHeader.background = null
            binding.sectionJump.background = null
        }
        applyJumpCollapse(progress, density)
        applyCommandCollapse(progress, density)
        updateJumpSelection(scrollY)
    }

    private fun applyJumpCollapse(progress: Float, density: Float) {
        val jumpHeight = (CommandCollapse.jumpHeightDp(progress) * density).toInt()
        val jumpPad = (CommandCollapse.jumpPaddingDp(progress) * density).toInt()
        val jumpIcon = (HeaderCollapse.lerp(20f, 16f, progress) * density).toInt()
        binding.sectionJump.setPadding(
            binding.sectionJump.paddingLeft,
            jumpPad,
            binding.sectionJump.paddingRight,
            jumpPad,
        )
        listOf(binding.jumpCommands, binding.jumpRecent).forEach { button ->
            button.layoutParams = button.layoutParams.apply { height = jumpHeight }
            button.minHeight = jumpHeight
            button.iconSize = jumpIcon
        }
        binding.sectionJump.elevation = if (progress > 0f) 4f * density else 0f
    }

    private fun applyCommandCollapse(progress: Float, density: Float) {
        val minHeight = (CommandCollapse.minHeightDp(progress) * density).toInt()
        val padV = (CommandCollapse.paddingVerticalDp(progress) * density).toInt()
        val titleSp = CommandCollapse.titleSizeSp(progress)
        val iconSize = (CommandCollapse.iconSizeDp(progress) * density).toInt()
        val hideHint = CommandCollapse.hideHint(progress)
        for (index in 0 until binding.actions.childCount) {
            val row = binding.actions.getChildAt(index)
            val title = row.findViewById<TextView>(R.id.actionTitle) ?: continue
            val hint = row.findViewById<TextView>(R.id.actionHint)
            val body = row.findViewById<View>(R.id.actionBody)
            val icon = row.findViewById<ImageView>(R.id.actionIcon)
            row.minimumHeight = minHeight
            body?.minimumHeight = minHeight
            body?.setPadding(body.paddingLeft, padV, body.paddingRight, padV)
            title.setTextSize(TypedValue.COMPLEX_UNIT_SP, titleSp)
            icon?.layoutParams = icon.layoutParams.apply {
                width = iconSize
                height = iconSize
            }
            if (hint != null && hint.text.isNotBlank()) {
                hint.visibility = if (hideHint) View.GONE else View.VISIBLE
            }
        }
    }

    private fun updateJumpSelection(scrollY: Int) {
        val recentTop = offsetTop(binding.historySection, binding.contentScroll.getChildAt(0))
        val showingRecent = scrollY + (24 * resources.displayMetrics.density).toInt() >= recentTop
        styleJump(binding.jumpCommands, selected = !showingRecent)
        styleJump(binding.jumpRecent, selected = showingRecent)
    }

    private fun styleJump(button: MaterialButton, selected: Boolean) {
        button.alpha = if (selected) 1f else 0.72f
        button.strokeWidth = ((if (selected) 2f else 1f) * resources.displayMetrics.density).toInt()
    }

    private fun jumpToCommands() {
        binding.contentScroll.post {
            binding.contentScroll.smoothScrollTo(
                0,
                offsetTop(binding.commandsSection, binding.contentScroll.getChildAt(0)),
            )
        }
    }

    private fun sendTypedPhrase() {
        if (PlayUpdate.blocksApp(playUpdatePhase)) return
        val spoken = binding.phrase.text?.toString().orEmpty()
        collapseComposer()
        scrollToLatestCommand = true
        runPhrase(spoken)
        clearPhraseField()
    }

    private fun expandComposer() {
        if (PlayUpdate.blocksApp(playUpdatePhase)) return
        composerExpanded = true
        binding.collapsedSend.visibility = View.GONE
        binding.composerSection.visibility = View.VISIBLE
        binding.phrase.requestFocus()
        binding.phrase.post {
            getSystemService(InputMethodManager::class.java)
                ?.showSoftInput(binding.phrase, InputMethodManager.SHOW_IMPLICIT)
        }
    }

    private fun collapseComposer() {
        composerExpanded = false
        binding.composerSection.visibility = View.GONE
        binding.collapsedSend.visibility = View.VISIBLE
        binding.phrase.clearFocus()
        getSystemService(InputMethodManager::class.java)
            ?.hideSoftInputFromWindow(binding.phrase.windowToken, 0)
    }

    private fun clearPhraseField() {
        if (::binding.isInitialized) binding.phrase.setText("")
    }

    private fun onGlassesCommandLogged() {
        clearPhraseField()
        collapseComposer()
        scrollToLatestCommand = true
        showCommandHistory()
    }

    private fun maybeScrollToNewHistory() {
        val newest = CommandLog.entries(this).firstOrNull()?.at ?: 0L
        if (newest > lastSeenHistoryAt) {
            scrollToLatestCommand = true
            clearPhraseField()
            showCommandHistory()
        }
    }

    private fun touchInside(view: View, event: MotionEvent): Boolean {
        if (view.visibility != View.VISIBLE) return false
        val bounds = Rect()
        view.getGlobalVisibleRect(bounds)
        return bounds.contains(event.rawX.toInt(), event.rawY.toInt())
    }

    private fun openSettings(showService: Boolean = false) {
        if (PlayUpdate.blocksApp(playUpdatePhase)) return
        startActivity(
            Intent(this, SettingsActivity::class.java)
                .putExtra(SettingsActivity.EXTRA_SHOW_SERVICE, showService),
        )
    }

    private fun showEchoDeviceStatus(text: String) {
        binding.echoDeviceStatus.text = text
        binding.echoDeviceStatus.visibility = if (text.isBlank()) View.GONE else View.VISIBLE
    }

    private fun showServerStatus(text: String, ok: Boolean) {
        val checking = text == getString(R.string.status_checking)
        val showAlert = !ok && !checking
        binding.status.visibility = if (showAlert) View.VISIBLE else View.GONE
        binding.status.text = getString(R.string.status_offline_short)
        binding.status.setTextColor(MaterialColors.getColor(binding.status, androidx.appcompat.R.attr.colorError))
        binding.serviceAlert.visibility = if (showAlert) View.VISIBLE else View.GONE
        binding.serviceAlertText.text = text
        binding.serverStatus.contentDescription = "${getString(R.string.status_open_settings)} $text"
        val dot = when {
            checking -> R.color.primary
            ok -> R.color.status_live
            else -> R.color.error
        }
        binding.statusDot.backgroundTintList = ColorStateList.valueOf(ContextCompat.getColor(this, dot))
    }

    private fun updateEchoDevices(result: CallResult) {
        val response = result as? CallResult.Devices
        val onlineDevices = response?.devices.orEmpty().filter { it.online }
        val savedId = getSharedPreferences("meta_home", MODE_PRIVATE)
            .getString("selected_echo_id", null)
        val adapter = ArrayAdapter(this, R.layout.item_echo, onlineDevices)
        adapter.setDropDownViewResource(R.layout.item_echo_dropdown)
        updatingEchoDevices = true
        try {
            binding.echoDevice.adapter = adapter
            binding.echoDevice.isEnabled = onlineDevices.isNotEmpty()

            if (onlineDevices.isEmpty()) {
                showEchoDeviceStatus(
                    when (result) {
                        is CallResult.Rejected -> result.spoken
                        else -> getString(R.string.echo_devices_empty)
                    },
                )
                return
            }

            showEchoDeviceStatus("")
            val chosen = EchoTarget.choose(onlineDevices, savedId, response?.defaultDeviceId)
            val selected = onlineDevices.indexOfFirst { it.id == chosen?.id }
            binding.echoDevice.setSelection(if (selected >= 0) selected else 0)
        } finally {
            updatingEchoDevices = false
        }
    }

    private fun deliverPendingPhrase(actionsAvailable: Boolean) {
        val pending = pendingPhrase ?: return
        pendingPhrase = null
        if (!actionsAvailable) {
            executingVoiceCommand = false
            report("Can't reach Meta Home", command = true)
            return
        }
        runPhrase(pending)
    }

    private fun showPlayUpdate() {
        appUpdateManager.appUpdateInfo
            .addOnSuccessListener { info ->
                val status = info.installStatus()
                val downloaded = status == InstallStatus.DOWNLOADED
                val working = playUpdateWorking ||
                    status == InstallStatus.PENDING ||
                    status == InstallStatus.DOWNLOADING ||
                    status == InstallStatus.INSTALLING
                val available = info.updateAvailability() == UpdateAvailability.UPDATE_AVAILABLE &&
                    (info.isUpdateTypeAllowed(AppUpdateType.FLEXIBLE) || info.isUpdateTypeAllowed(AppUpdateType.IMMEDIATE))
                val inProgress = info.updateAvailability() == UpdateAvailability.DEVELOPER_TRIGGERED_UPDATE_IN_PROGRESS
                applyPlayUpdatePhase(
                    PlayUpdate.phase(
                        downloaded = downloaded,
                        working = working,
                        available = available,
                        inProgress = inProgress,
                    ),
                )
                if (
                    inProgress &&
                    info.isUpdateTypeAllowed(AppUpdateType.IMMEDIATE) &&
                    status != InstallStatus.PENDING &&
                    status != InstallStatus.DOWNLOADING &&
                    status != InstallStatus.INSTALLING
                ) {
                    resumeImmediatePlayUpdate(info)
                }
            }
            .addOnFailureListener {
                playUpdateWorking = false
                completingPlayUpdate = false
                applyPlayUpdatePhase(PlayUpdatePhase.HIDDEN)
            }
    }

    private fun applyPlayUpdatePhase(phase: PlayUpdatePhase) {
        if (!::binding.isInitialized) return
        playUpdatePhase = phase
        val blocking = PlayUpdate.blocksApp(phase)
        (application as MetaHomeApplication).commandsBlocked = blocking
        playUpdateBack.isEnabled = blocking
        binding.playUpdateOverlay.visibility = if (blocking) View.VISIBLE else View.GONE
        binding.mainContent.importantForAccessibility = if (blocking) {
            View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
        } else {
            View.IMPORTANT_FOR_ACCESSIBILITY_AUTO
        }
        binding.playUpdateSpinner.visibility = if (PlayUpdate.showSpinner(phase)) View.VISIBLE else View.GONE
        binding.playUpdateButton.visibility = if (PlayUpdate.showAction(phase)) View.VISIBLE else View.GONE
        binding.playUpdateButton.setText(R.string.play_update)
        binding.playUpdate.setText(
            when (phase) {
                PlayUpdatePhase.WORKING -> R.string.play_update_working
                PlayUpdatePhase.READY -> R.string.play_update_ready
                else -> R.string.play_update_available
            },
        )
        if (blocking) {
            collapseComposer()
            startPlayUpdateComments()
            binding.playUpdateOverlay.requestFocus()
        } else {
            stopPlayUpdateComments()
        }
        if (phase == PlayUpdatePhase.READY) {
            completePlayUpdate()
        }
    }

    private fun startPlayUpdateComments() {
        if (binding.playUpdateComment.text.isNullOrBlank()) {
            showNextPlayUpdateComment()
        }
        playUpdateComments.removeCallbacks(rotatePlayUpdateComment)
        playUpdateComments.postDelayed(rotatePlayUpdateComment, PlayUpdate.COMMENT_INTERVAL_MS)
    }

    private fun stopPlayUpdateComments() {
        playUpdateComments.removeCallbacks(rotatePlayUpdateComment)
    }

    private fun showNextPlayUpdateComment() {
        val comments = resources.getStringArray(R.array.play_update_comments)
        lastPlayUpdateComment = PlayUpdateComments.nextIndex(
            comments.size,
            lastPlayUpdateComment,
            comments.indices.random(),
        )
        if (lastPlayUpdateComment >= 0) {
            binding.playUpdateComment.text = comments[lastPlayUpdateComment]
        }
    }

    private fun startPlayUpdate() {
        appUpdateManager.appUpdateInfo.addOnSuccessListener { info ->
            if (info.installStatus() == InstallStatus.DOWNLOADED) {
                completePlayUpdate()
                return@addOnSuccessListener
            }
            val type = when {
                info.isUpdateTypeAllowed(AppUpdateType.FLEXIBLE) -> AppUpdateType.FLEXIBLE
                info.isUpdateTypeAllowed(AppUpdateType.IMMEDIATE) -> AppUpdateType.IMMEDIATE
                else -> return@addOnSuccessListener
            }
            launchPlayUpdate(info, type)
        }
    }

    private fun resumeImmediatePlayUpdate(info: AppUpdateInfo) {
        launchPlayUpdate(info, AppUpdateType.IMMEDIATE)
    }

    private fun launchPlayUpdate(
        info: AppUpdateInfo,
        type: Int,
    ) {
        try {
            appUpdateManager.startUpdateFlowForResult(
                info,
                playUpdateLauncher,
                AppUpdateOptions.newBuilder(type).build(),
            )
        } catch (error: Exception) {
            Log.w(VOICE_TAG, "play_update_start_failed=${error.javaClass.simpleName}")
        }
    }

    private fun completePlayUpdate() {
        if (completingPlayUpdate) return
        completingPlayUpdate = true
        appUpdateManager.completeUpdate()
            .addOnFailureListener {
                completingPlayUpdate = false
                binding.playUpdateButton.visibility = View.VISIBLE
                binding.playUpdateButton.setText(R.string.play_update_restart)
            }
    }

    private fun showCommandHistory() {
        if (!::binding.isInitialized) return
        val entries = CommandLog.entries(this)
        binding.historyEntries.removeAllViews()
        binding.history.visibility = if (entries.isEmpty()) View.VISIBLE else View.GONE
        if (entries.isEmpty()) {
            binding.history.setText(R.string.command_history_empty)
            return
        }
        val format = DateFormat.getDateTimeInstance(DateFormat.SHORT, DateFormat.SHORT)
        entries.forEach { entry ->
            val row = layoutInflater.inflate(R.layout.item_history, binding.historyEntries, false)
            row.findViewById<ImageView>(R.id.historyIcon)
                .setImageResource(CommandIcons.drawableForHistory(entry.heard, availableActions))
            row.findViewById<TextView>(R.id.historyHeard).text =
                entry.heard.ifBlank { getString(R.string.wearable_heard_empty) }
            row.findViewById<TextView>(R.id.historyTime).text = format.format(Date(entry.at))
            row.findViewById<TextView>(R.id.historyResult).text = entry.result
            binding.historyEntries.addView(row)
        }
        val newest = entries.first().at
        if (scrollToLatestCommand) {
            scrollToLatestCommand = false
            lastSeenHistoryAt = newest
            scrollHistoryIntoView()
        } else if (newest > lastSeenHistoryAt) {
            lastSeenHistoryAt = newest
        }
    }

    private fun scrollHistoryIntoView() {
        binding.contentScroll.post {
            val target = binding.historyLabel
            binding.contentScroll.smoothScrollTo(0, offsetTop(target, binding.contentScroll.getChildAt(0)))
        }
    }

    private fun offsetTop(view: View, ancestor: View): Int {
        var top = 0
        var current: View? = view
        while (current != null && current !== ancestor) {
            top += current.top
            current = current.parent as? View
        }
        return top
    }

    private fun runPhrase(spoken: String) {
        if (PlayUpdate.blocksApp(playUpdatePhase)) return
        val heard = spoken.trim()
        lastHeard = heard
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
            showWearableStatus(getString(R.string.wearable_evaluating))
            return
        }
        val actionId = PhraseNormalizer.actionId(heard, availableActions)
        if (actionId == null) {
            val phraseCount = availableActions.sumOf { it.phrases.size }
            Log.w(
                VOICE_TAG,
                "phrase_action_match=false; loaded_actions=${availableActions.size}; loaded_phrases=$phraseCount",
            )
            executingVoiceCommand = false
            report(missedCommandReply(heard), command = true)
            return
        }
        Log.i(VOICE_TAG, "phrase_action_match=true")
        execute(actionId, spoken.trim())
    }

    private fun confirmationFor(actionId: String): String? {
        val pending = pendingConfirmation
        pendingConfirmation = null
        if (pending == null || pending.actionId != actionId || android.os.SystemClock.elapsedRealtime() > pending.expiresAt) {
            return null
        }
        return pending.confirmationId
    }

    private fun execute(
        actionId: String,
        spoken: String,
        confirmationId: String? = null,
        usePending: Boolean = false,
    ) {
        if (PlayUpdate.blocksApp(playUpdatePhase)) return
        if (executingVoiceCommand) {
            queuedExecute = QueuedExecute(actionId, spoken, confirmationId, usePending)
            Log.i(VOICE_TAG, "action_queued actionId=$actionId")
            speakProgress(getString(R.string.wearable_queued))
            return
        }
        val token = confirmationId ?: if (usePending) confirmationFor(actionId) else {
            pendingConfirmation = null
            null
        }
        val device = binding.echoDevice.selectedItem as? EchoDevice
        if (device == null || !device.online) {
            Log.w(VOICE_TAG, "action_rejected; reason=no_online_echo")
            executingVoiceCommand = false
            report(getString(R.string.echo_device_required), command = true)
            return
        }
        val connection = CredentialStore(this).read() ?: run {
            Log.w(VOICE_TAG, "action_rejected; reason=no_server_connection")
            executingVoiceCommand = false
            report("Set up the Meta Home connection first", command = true)
            return
        }
        executingVoiceCommand = true
        speakProgress(getString(R.string.wearable_sending))
        binding.run.isEnabled = false
        binding.collapsedSend.isEnabled = false
        val api = MetaHomeApi(connection.baseUrl, connection.clientId, connection.clientSecret)
        Log.i(
            VOICE_TAG,
            "action_execute actionId=$actionId confirmed=${token != null} echo=${device.name}",
        )
        lifecycleScope.launch {
            val result = withContext(Dispatchers.IO) {
                runCatching { api.execute(actionId, device.id, token) }
                    .getOrElse { CallResult.Rejected("Can't reach Meta Home") }
            }
            binding.run.isEnabled = true
            binding.collapsedSend.isEnabled = true
            when (result) {
                is CallResult.Accepted -> {
                    Log.i(VOICE_TAG, "action_result=accepted actionId=$actionId")
                    report(getString(R.string.wearable_done, result.message.ifBlank { spoken }), command = true)
                    executingVoiceCommand = false
                }
                is CallResult.NeedsConfirmation -> {
                    Log.i(VOICE_TAG, "action_result=confirmation_required actionId=$actionId")
                    pendingConfirmation = PendingConfirmation(
                        actionId,
                        result.confirmationId,
                        android.os.SystemClock.elapsedRealtime() + 30_000,
                    )
                    report(result.spoken, command = true)
                    executingVoiceCommand = false
                }
                is CallResult.Rejected -> {
                    Log.w(VOICE_TAG, "action_result=rejected actionId=$actionId")
                    report(result.spoken, command = true)
                    executingVoiceCommand = false
                }
                else -> {
                    Log.w(VOICE_TAG, "action_result=unexpected actionId=$actionId")
                    report("Can't reach Meta Home", command = true)
                    executingVoiceCommand = false
                }
            }
            executingVoiceCommand = false
            val queued = queuedExecute
            queuedExecute = null
            if (queued != null) {
                execute(queued.actionId, queued.spoken, queued.confirmationId, queued.usePending)
            }
        }
    }

    private data class QueuedExecute(
        val actionId: String,
        val spoken: String,
        val confirmationId: String?,
        val usePending: Boolean,
    )

    private fun missedCommandReply(heard: String): String {
        val suggestion = PhraseNormalizer.examplePhrase(heard, availableActions)
        if (suggestion == null) {
            val shown = heard.ifEmpty { getString(R.string.wearable_heard_empty) }
            return getString(R.string.wearable_not_understood_heard, shown)
        }
        if (heard.isEmpty()) return getString(R.string.wearable_not_understood_try_only, suggestion)
        return getString(R.string.wearable_not_understood_try, heard, suggestion)
    }

    private fun speakProgress(text: String) {
        speech?.speak(text, TextToSpeech.QUEUE_FLUSH, null, "meta-home-progress")
    }

    private fun report(text: String, command: Boolean = false) {
        if (command) {
            CommandLog.append(this, lastHeard, text)
            scrollToLatestCommand = true
            showCommandHistory()
        }
        speech?.speak(text, TextToSpeech.QUEUE_FLUSH, null, "meta-home")
    }
}
