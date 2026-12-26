package com.cwhateverc.metahome

import android.content.res.ColorStateList
import android.os.Bundle
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.lifecycle.lifecycleScope
import com.cwhateverc.metahome.databinding.ActivitySettingsBinding
import com.google.android.material.color.MaterialColors
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

class SettingsActivity : AppCompatActivity() {
    companion object {
        const val EXTRA_SHOW_SERVICE = "show_service"
    }

    private lateinit var binding: ActivitySettingsBinding

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        prepareMetaHomeWindow()
        binding = ActivitySettingsBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.applySystemBarInsets()
        binding.toolbar.setNavigationOnClickListener { finish() }
        val appVersion = packageManager.getPackageInfo(packageName, 0).versionName.orEmpty()
        binding.appVersion.text = getString(R.string.app_version, appVersion)
        val themeId = when (ThemePreference.read(this)) {
            ThemePreference.LIGHT -> R.id.themeLight
            ThemePreference.DARK -> R.id.themeDark
            else -> R.id.themeAuto
        }
        binding.theme.check(themeId)
        binding.theme.addOnButtonCheckedListener { _, checkedId, isChecked ->
            if (!isChecked) return@addOnButtonCheckedListener
            val theme = when (checkedId) {
                R.id.themeLight -> ThemePreference.LIGHT
                R.id.themeDark -> ThemePreference.DARK
                else -> ThemePreference.AUTO
            }
            if (theme != ThemePreference.read(this)) ThemePreference.save(this, theme)
        }
        binding.readyGreeting.isChecked = GreetingPreference.enabled(this)
        binding.readyGreeting.setOnCheckedChangeListener { _, checked ->
            if (checked != GreetingPreference.enabled(this)) GreetingPreference.save(this, checked)
        }
        val store = CredentialStore(this)
        store.read()?.let { saved ->
            binding.baseUrl.setText(saved.baseUrl)
            binding.clientId.setText(saved.clientId)
        }

        binding.refreshServer.setOnClickListener { refreshService() }
        binding.save.setOnClickListener {
            val secret = binding.clientSecret.text.toString().ifEmpty {
                store.read()?.clientSecret.orEmpty()
            }
            val saved = store.save(
                binding.baseUrl.text.toString(),
                binding.clientId.text.toString(),
                secret,
            )
            if (saved) {
                finish()
            } else if (ApiMessages.baseUrl(binding.baseUrl.text.toString()) == null) {
                binding.baseUrl.error = getString(R.string.base_url_hint)
            } else {
                binding.clientSecret.error = getString(R.string.client_secret)
            }
        }
        if (intent.getBooleanExtra(EXTRA_SHOW_SERVICE, false)) {
            binding.serviceSection.post {
                binding.settingsScroll.smoothScrollTo(0, binding.serviceSection.top)
            }
        }
    }

    override fun onResume() {
        super.onResume()
        if ((application as MetaHomeApplication).commandsBlocked) {
            finish()
            return
        }
        refreshService()
    }

    private fun refreshService() {
        val connection = CredentialStore(this).read()
        if (connection == null) {
            showServerStatus(getString(R.string.status_needs_connection), false)
            return
        }
        showServerStatus(getString(R.string.status_checking), true)
        val api = MetaHomeApi(connection.baseUrl, connection.clientId, connection.clientSecret)
        lifecycleScope.launch {
            val health = withContext(Dispatchers.IO) { runCatching { api.health() }.getOrNull() }
            val serverText = when (health) {
                is CallResult.Ready -> {
                    val version = health.version.trim()
                    if (version.isEmpty()) getString(R.string.server_ready) else getString(R.string.server_version, version)
                }
                is CallResult.Rejected -> health.spoken
                else -> "Can't reach Meta Home"
            }
            showServerStatus(serverText, health is CallResult.Ready)
        }
    }

    private fun showServerStatus(text: String, ok: Boolean) {
        binding.status.text = text
        val checking = text == getString(R.string.status_checking)
        val textAttr = when {
            checking -> com.google.android.material.R.attr.colorOnSurfaceVariant
            ok -> com.google.android.material.R.attr.colorOnSurface
            else -> androidx.appcompat.R.attr.colorError
        }
        binding.status.setTextColor(MaterialColors.getColor(binding.status, textAttr))
        val dot = when {
            checking -> R.color.primary
            ok -> R.color.status_live
            else -> R.color.error
        }
        binding.statusDot.backgroundTintList = ColorStateList.valueOf(ContextCompat.getColor(this, dot))
    }
}
