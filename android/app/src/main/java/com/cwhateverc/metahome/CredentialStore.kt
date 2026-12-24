package com.cwhateverc.metahome

import android.content.Context
import android.content.SharedPreferences
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import androidx.core.content.edit
import java.io.IOException
import java.security.GeneralSecurityException
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

internal class CredentialStore(context: Context) {
    private val prefs: SharedPreferences =
        context.getSharedPreferences(FILE, Context.MODE_PRIVATE)

    fun read(): Connection? {
        val rawUrl = prefs.getString(KEY_URL, "").orEmpty()
        val rawId = prefs.getString(KEY_ID, "").orEmpty()
        val rawSecret = prefs.getString(KEY_SECRET, "").orEmpty()
        if (rawUrl.isEmpty() || rawId.isEmpty() || rawSecret.isEmpty()) return null

        val baseUrl = ApiMessages.baseUrl(decrypt(rawUrl) ?: return null) ?: return null
        val clientId = (decrypt(rawId) ?: return null).trim()
        val clientSecret = decrypt(rawSecret) ?: return null
        if (clientId.isEmpty() || clientSecret.isEmpty()) return null
        return Connection(baseUrl, clientId, clientSecret)
    }

    fun save(baseUrl: String, clientId: String, clientSecret: String): Boolean {
        val url = ApiMessages.baseUrl(baseUrl) ?: return false
        val trimmedId = clientId.trim()
        if (trimmedId.isEmpty() || clientSecret.isEmpty()) return false

        val encryptedUrl = encrypt(url) ?: return false
        val encryptedId = encrypt(trimmedId) ?: return false
        val encryptedSecret = encrypt(clientSecret) ?: return false

        prefs.edit(commit = true) {
            clear()
            putString(KEY_URL, encryptedUrl)
            putString(KEY_ID, encryptedId)
            putString(KEY_SECRET, encryptedSecret)
        }
        return true
    }

    private fun getKey(): SecretKey? {
        val keyStore = KeyStore.getInstance(KEYSTORE_PROVIDER).apply { load(null) }
        return keyStore.getKey(KEY_ALIAS, null) as? SecretKey
    }

    private fun getOrCreateKey(): SecretKey {
        getKey()?.let { return it }
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE_PROVIDER)
        val spec = KeyGenParameterSpec.Builder(
            KEY_ALIAS,
            KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
        )
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(KEY_SIZE_BITS)
            .build()
        generator.init(spec)
        return generator.generateKey()
    }

    private fun encrypt(plaintext: String): String? = try {
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.ENCRYPT_MODE, getOrCreateKey())
        val encrypted = cipher.doFinal(plaintext.toByteArray(Charsets.UTF_8))
        val iv = Base64.encodeToString(cipher.iv, Base64.NO_WRAP)
        val payload = Base64.encodeToString(encrypted, Base64.NO_WRAP)
        "$iv$SEPARATOR$payload"
    } catch (_: GeneralSecurityException) {
        null
    } catch (_: IOException) {
        null
    }

    private fun decrypt(encoded: String): String? {
        val parts = encoded.split(SEPARATOR)
        if (parts.size != 2) return null
        return try {
            val iv = Base64.decode(parts[0], Base64.NO_WRAP)
            val ciphertext = Base64.decode(parts[1], Base64.NO_WRAP)
            val key = getKey() ?: return null
            val cipher = Cipher.getInstance(TRANSFORMATION)
            cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(GCM_TAG_BITS, iv))
            String(cipher.doFinal(ciphertext), Charsets.UTF_8)
        } catch (_: GeneralSecurityException) {
            null
        } catch (_: IOException) {
            null
        } catch (_: IllegalArgumentException) {
            null
        }
    }

    internal data class Connection(val baseUrl: String, val clientId: String, val clientSecret: String)

    private companion object {
        const val FILE = "meta_home_connection"
        const val KEY_URL = "base_url"
        const val KEY_ID = "client_id"
        const val KEY_SECRET = "client_secret"
        const val KEYSTORE_PROVIDER = "AndroidKeyStore"
        const val KEY_ALIAS = "meta_home_connection_aes_key"
        const val TRANSFORMATION = "AES/GCM/NoPadding"
        const val KEY_SIZE_BITS = 256
        const val GCM_TAG_BITS = 128
        const val SEPARATOR = ":"
    }
}
