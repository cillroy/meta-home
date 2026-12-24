package com.cwhateverc.metahome

import android.content.Intent
import android.os.Bundle
import android.view.View
import android.widget.Button
import android.widget.ImageView
import android.widget.TextView
import androidx.appcompat.app.AppCompatActivity
import androidx.lifecycle.lifecycleScope
import com.cwhateverc.metahome.databinding.ActivityAllDevicesBinding
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

class AllDevicesActivity : AppCompatActivity() {
    companion object {
        const val EXTRA_ACTION_ID = "action_id"
    }

    private lateinit var binding: ActivityAllDevicesBinding
    private var actions: List<HomeAction> = emptyList()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        prepareMetaHomeWindow()
        binding = ActivityAllDevicesBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.allDevicesRoot.applySystemBarInsets()
        binding.toolbar.setNavigationOnClickListener { finish() }
        binding.resetView.setOnClickListener {
            ActionViewPreference.reset(this)
            render()
        }
        loadActions()
    }

    override fun onResume() {
        super.onResume()
        if ((application as MetaHomeApplication).commandsBlocked) {
            finish()
        }
    }

    private fun loadActions() {
        val connection = CredentialStore(this).read()
        if (connection == null) {
            binding.allActions.addView(TextView(this).apply {
                text = getString(R.string.status_needs_connection)
            })
            return
        }
        val api = MetaHomeApi(connection.baseUrl, connection.clientId, connection.clientSecret)
        lifecycleScope.launch {
            val loaded = withContext(Dispatchers.IO) { runCatching { api.actions() }.getOrNull() }
            val result = loaded as? CallResult.Actions
            if (result == null) {
                binding.allActions.addView(TextView(this@AllDevicesActivity).apply {
                    text = getString(R.string.status_offline_short)
                })
                return@launch
            }
            actions = result.actions
            render()
        }
    }

    private fun render() {
        val pinned = ActionViewPreference.pinnedIds(this).filter { id -> actions.any { it.id == id } }
        binding.pinnedActions.removeAllViews()
        binding.allActions.removeAllViews()
        binding.pinnedLabel.visibility = if (pinned.isEmpty()) View.GONE else View.VISIBLE
        pinned.forEachIndexed { index, actionId ->
            val action = actions.first { it.id == actionId }
            binding.pinnedActions.addView(manageRow(action, pinned = true, canMoveUp = index > 0, canMoveDown = index < pinned.lastIndex))
        }
        ActionBoard.grouped(actions).forEach { group ->
            binding.allActions.addView(layoutInflater.inflate(R.layout.item_device_header, binding.allActions, false).apply {
                findViewById<TextView>(R.id.deviceHeader).text = group.label
            })
            group.actions.forEach { action ->
                binding.allActions.addView(
                    manageRow(
                        action,
                        pinned = action.id in pinned,
                        canMoveUp = false,
                        canMoveDown = false,
                    ),
                )
            }
        }
    }

    private fun manageRow(
        action: HomeAction,
        pinned: Boolean,
        canMoveUp: Boolean,
        canMoveDown: Boolean,
    ): View {
        val row = layoutInflater.inflate(R.layout.item_manage_action, binding.allActions, false)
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
        row.findViewById<Button>(R.id.runAction).setOnClickListener {
            setResult(RESULT_OK, Intent().putExtra(EXTRA_ACTION_ID, action.id))
            finish()
        }
        row.findViewById<Button>(R.id.pinAction).apply {
            text = getString(if (pinned) R.string.unpin_action else R.string.pin_action)
            setOnClickListener {
                ActionViewPreference.save(
                    this@AllDevicesActivity,
                    ActionBoard.togglePin(ActionViewPreference.pinnedIds(this@AllDevicesActivity), action.id),
                )
                render()
            }
        }
        row.findViewById<Button>(R.id.moveUp).apply {
            visibility = if (canMoveUp) View.VISIBLE else View.GONE
            setOnClickListener {
                ActionViewPreference.save(
                    this@AllDevicesActivity,
                    ActionBoard.movePin(ActionViewPreference.pinnedIds(this@AllDevicesActivity), action.id, -1),
                )
                render()
            }
        }
        row.findViewById<Button>(R.id.moveDown).apply {
            visibility = if (canMoveDown) View.VISIBLE else View.GONE
            setOnClickListener {
                ActionViewPreference.save(
                    this@AllDevicesActivity,
                    ActionBoard.movePin(ActionViewPreference.pinnedIds(this@AllDevicesActivity), action.id, 1),
                )
                render()
            }
        }
        return row
    }
}
