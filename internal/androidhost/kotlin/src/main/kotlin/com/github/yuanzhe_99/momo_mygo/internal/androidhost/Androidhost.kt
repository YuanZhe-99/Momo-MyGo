package com.github.yuanzhe_99.momo_mygo.internal.androidhost

import android.app.KeyguardManager
import android.content.Context
import android.hardware.Sensor
import android.hardware.SensorManager
import android.hardware.biometrics.BiometricPrompt
import android.media.MediaCodecInfo
import android.media.MediaCodecList
import android.net.Uri
import android.os.Build
import android.os.CancellationSignal
import android.os.Handler
import android.os.Looper
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import android.view.ViewGroup
import android.widget.FrameLayout
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.PlaybackParameters
import androidx.media3.common.Player
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.ui.PlayerView
import androidx.window.layout.FoldingFeature
import androidx.window.layout.WindowInfoTracker
import dev.mygo.*
import java.io.File
import java.security.KeyStore
import java.security.SecureRandom
import java.util.concurrent.CopyOnWriteArrayList
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import kotlin.coroutines.resume
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine

/** Creates the Android platform host bridge for Go. */
fun makeHost(): Host = AndroidHost()

private class AndroidHost : Host {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    override fun info(): DeviceInfo {
        val ctx = Native.context
        val sensors = ctx.getSystemService(Context.SENSOR_SERVICE) as? SensorManager
        val hasHinge = Build.VERSION.SDK_INT >= 30 && sensors?.getDefaultSensor(Sensor.TYPE_HINGE_ANGLE) != null
        return DeviceInfo(
            androidVersion = Build.VERSION.RELEASE ?: "",
            sdk = Build.VERSION.SDK_INT.toLong(),
            manufacturer = Build.MANUFACTURER ?: "",
            model = Build.MODEL ?: "",
            abIs = Build.SUPPORTED_ABIS.joinToString(","),
            filesDir = ctx.filesDir.absolutePath,
            cacheDir = ctx.cacheDir.absolutePath,
            hasHingeSensor = hasHinge,
        )
    }

    override fun dynamicPalette(): MaterialPalette {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) {
            return MaterialPalette(
                available = false,
                primaryLight = 0u, onPrimaryLight = 0u, primaryContainerLight = 0u, onPrimaryContainerLight = 0u,
                secondaryContainerLight = 0u, onSecondaryContainerLight = 0u, surfaceLight = 0u,
                surfaceContainerLowLight = 0u, surfaceContainerLight = 0u, surfaceContainerHighLight = 0u,
                onSurfaceLight = 0u, onSurfaceVariantLight = 0u, outlineVariantLight = 0u,
                primaryDark = 0u, onPrimaryDark = 0u, primaryContainerDark = 0u, onPrimaryContainerDark = 0u,
                secondaryContainerDark = 0u, onSecondaryContainerDark = 0u, surfaceDark = 0u,
                surfaceContainerLowDark = 0u, surfaceContainerDark = 0u, surfaceContainerHighDark = 0u,
                onSurfaceDark = 0u, onSurfaceVariantDark = 0u, outlineVariantDark = 0u,
            )
        }
        val ctx = Native.context
        fun c(resId: Int): UInt = ctx.getColor(resId).toUInt()
        return MaterialPalette(
            available = true,
            primaryLight = c(android.R.color.system_accent1_600),
            onPrimaryLight = c(android.R.color.system_accent1_0),
            primaryContainerLight = c(android.R.color.system_accent1_100),
            onPrimaryContainerLight = c(android.R.color.system_accent1_900),
            secondaryContainerLight = c(android.R.color.system_accent2_100),
            onSecondaryContainerLight = c(android.R.color.system_accent2_900),
            surfaceLight = c(android.R.color.system_neutral1_10),
            surfaceContainerLowLight = c(android.R.color.system_neutral1_50),
            surfaceContainerLight = c(android.R.color.system_neutral1_100),
            surfaceContainerHighLight = c(android.R.color.system_neutral1_200),
            onSurfaceLight = c(android.R.color.system_neutral1_900),
            onSurfaceVariantLight = c(android.R.color.system_neutral2_700),
            outlineVariantLight = c(android.R.color.system_neutral2_200),
            primaryDark = c(android.R.color.system_accent1_200),
            onPrimaryDark = c(android.R.color.system_accent1_800),
            primaryContainerDark = c(android.R.color.system_accent1_700),
            onPrimaryContainerDark = c(android.R.color.system_accent1_100),
            secondaryContainerDark = c(android.R.color.system_accent2_700),
            onSecondaryContainerDark = c(android.R.color.system_accent2_100),
            surfaceDark = c(android.R.color.system_neutral1_900),
            surfaceContainerLowDark = c(android.R.color.system_neutral1_800),
            surfaceContainerDark = c(android.R.color.system_neutral1_800),
            surfaceContainerHighDark = c(android.R.color.system_neutral1_700),
            onSurfaceDark = c(android.R.color.system_neutral1_100),
            onSurfaceVariantDark = c(android.R.color.system_neutral2_200),
            outlineVariantDark = c(android.R.color.system_neutral2_700),
        )
    }

    override fun decoders(): List<DecoderCap> {
        val out = mutableListOf<DecoderCap>()
        val mimeMap = mapOf(
            "video/av01" to "av1",
            "video/hevc" to "hevc",
            "video/avc" to "h264",
        )
        val codecs = MediaCodecList(MediaCodecList.ALL_CODECS).codecInfos
        for (info in codecs) {
            if (info.isEncoder) continue
            for (mime in info.supportedTypes) {
                val shortCodec = mimeMap[mime.lowercase()] ?: continue
                val hw = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    info.isHardwareAccelerated
                } else {
                    !info.name.startsWith("OMX.google.") && !info.name.startsWith("c2.android.")
                }
                var bit10 = false
                try {
                    val caps = info.getCapabilitiesForType(mime)
                    for (pl in caps.profileLevels) {
                        if ((shortCodec == "av1" && pl.profile == MediaCodecInfo.CodecProfileLevel.AV1ProfileMain10) ||
                            (shortCodec == "hevc" && pl.profile == MediaCodecInfo.CodecProfileLevel.HEVCProfileMain10)
                        ) {
                            bit10 = true
                            break
                        }
                    }
                } catch (_: Throwable) {
                }
                out.add(DecoderCap(codec = shortCodec, name = info.name, hardware = hw, bitDepth10 = bit10))
            }
        }
        return out.sortedByDescending { it.hardware }
    }

    override fun watchPosture(onChange: (Posture) -> Unit): AutoCloseable {
        val act = Native.activity ?: return NativeCloser {}
        val density = act.resources.displayMetrics.density.toDouble().coerceAtLeast(1.0)
        val job = scope.launch {
            try {
                WindowInfoTracker.getOrCreate(act).windowLayoutInfo(act).collect { layout ->
                    val fold = layout.displayFeatures.filterIsInstance<FoldingFeature>().firstOrNull()
                    if (fold == null) {
                        onChange(Posture(false, false, false, 0.0, 0.0, 0.0, 0.0))
                    } else {
                        val b = fold.bounds
                        onChange(
                            Posture(
                                halfOpened = fold.state == FoldingFeature.State.HALF_OPENED,
                                separating = fold.isSeparating,
                                vertical = fold.orientation == FoldingFeature.Orientation.VERTICAL,
                                hingeLeft = b.left / density,
                                hingeTop = b.top / density,
                                hingeRight = b.right / density,
                                hingeBottom = b.bottom / density,
                            )
                        )
                    }
                }
            } catch (_: Throwable) {
            }
        }
        return NativeCloser { job.cancel() }
    }

    override fun masterKey(): String {
        return try {
            val ctx = Native.context
            val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
            val alias = "momo-mygo-master"
            val secretKey: SecretKey = if (ks.containsAlias(alias)) {
                (ks.getEntry(alias, null) as KeyStore.SecretKeyEntry).secretKey
            } else {
                val kg = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
                kg.init(
                    KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                        .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                        .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                        .setKeySize(256)
                        .build()
                )
                kg.generateKey()
            }
            val file = File(ctx.noBackupFilesDir, "momo-master.bin")
            if (file.exists()) {
                val blob = file.readBytes()
                if (blob.size > 12) {
                    val iv = blob.copyOfRange(0, 12)
                    val ct = blob.copyOfRange(12, blob.size)
                    val cipher = Cipher.getInstance("AES/GCM/NoPadding")
                    cipher.init(Cipher.DECRYPT_MODE, secretKey, GCMParameterSpec(128, iv))
                    val raw = cipher.doFinal(ct)
                    return Base64.encodeToString(raw, Base64.NO_WRAP)
                }
            }
            val raw = ByteArray(32).also { SecureRandom().nextBytes(it) }
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, secretKey)
            val ct = cipher.doFinal(raw)
            file.writeBytes(cipher.iv + ct)
            Base64.encodeToString(raw, Base64.NO_WRAP)
        } catch (_: Throwable) {
            ""
        }
    }

    override suspend fun authenticateDevice(title: String, subtitle: String): Boolean {
        val ctx = Native.activity ?: Native.context
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.P) {
            throw NativeUnsupportedException()
        }
        val km = ctx.getSystemService(Context.KEYGUARD_SERVICE) as? KeyguardManager
        if (km == null || !km.isDeviceSecure) {
            throw NativeUnsupportedException()
        }
        return suspendCancellableCoroutine { cont ->
            mainHandler.post {
                try {
                    val cancel = CancellationSignal()
                    cont.invokeOnCancellation { cancel.cancel() }
                    val builder = BiometricPrompt.Builder(ctx)
                        .setTitle(title.ifEmpty { "Unlock Momo MyGo" })
                        .setSubtitle(subtitle)
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                        builder.setAllowedAuthenticators(
                            android.hardware.biometrics.BiometricManager.Authenticators.BIOMETRIC_WEAK or
                                android.hardware.biometrics.BiometricManager.Authenticators.DEVICE_CREDENTIAL
                        )
                    } else {
                        @Suppress("DEPRECATION")
                        builder.setDeviceCredentialAllowed(true)
                    }
                    builder.build().authenticate(
                        cancel,
                        ctx.mainExecutor,
                        object : BiometricPrompt.AuthenticationCallback() {
                            override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult?) {
                                if (cont.isActive) cont.resume(true)
                            }
                            override fun onAuthenticationError(errorCode: Int, errString: CharSequence?) {
                                if (cont.isActive) cont.resume(false)
                            }
                            override fun onAuthenticationFailed() {
                                // Keep prompt open until user succeeds or cancels.
                            }
                        }
                    )
                } catch (_: Throwable) {
                    if (cont.isActive) cont.resume(false)
                }
            }
        }
    }
}

/** Creates an embedded AndroidX Media3 ExoPlayer native view for MyGo UI. */
fun makeExoPlayerView(): ExoPlayerView = AndroidExoPlayerView(Native.activity ?: Native.context)

private class AndroidExoPlayerView(context: Context) : FrameLayout(context), ExoPlayerView {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val player: ExoPlayer = ExoPlayer.Builder(context).build()
    private val playerView: PlayerView = PlayerView(context).apply {
        useController = false
        player = this@AndroidExoPlayerView.player
        layoutParams = LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
    }
    private val watchers = CopyOnWriteArrayList<(PlaybackUpdate) -> Unit>()
    private var lastError: String = ""
    private var closed = false

    private val ticker = object : Runnable {
        override fun run() {
            if (closed) return
            emitState()
            if (watchers.isNotEmpty()) {
                mainHandler.postDelayed(this, 250L)
            }
        }
    }

    init {
        addView(playerView)
        player.addListener(object : Player.Listener {
            override fun onIsPlayingChanged(isPlaying: Boolean) = emitState()
            override fun onPlaybackStateChanged(playbackState: Int) = emitState()
            override fun onPlayerError(error: PlaybackException) {
                lastError = error.localizedMessage ?: error.errorCodeName
                emitState()
            }
        })
    }

    private fun emitState() {
        if (watchers.isEmpty()) return
        val vs = player.videoSize
        val upd = PlaybackUpdate(
            playing = player.isPlaying,
            positionMs = player.currentPosition.coerceAtLeast(0L),
            durationMs = player.duration.coerceAtLeast(0L),
            bufferedMs = player.bufferedPosition.coerceAtLeast(0L),
            videoWidth = vs.width.toLong(),
            videoHeight = vs.height.toLong(),
            error = lastError,
        )
        for (w in watchers) {
            w(upd)
        }
    }

    override fun close() {
        closed = true
        watchers.clear()
        mainHandler.removeCallbacks(ticker)
        playerView.player = null
        player.release()
    }

    override fun load(url: String, startMs: Long) {
        lastError = ""
        val item = MediaItem.fromUri(Uri.parse(url))
        player.setMediaItem(item, startMs.coerceAtLeast(0L))
        player.prepare()
        player.playWhenReady = true
        emitState()
    }

    override fun play() {
        player.play()
        emitState()
    }

    override fun pause() {
        player.pause()
        emitState()
    }

    override fun seekTo(posMs: Long) {
        player.seekTo(posMs.coerceAtLeast(0L))
        emitState()
    }

    override fun setSpeed(speed: Double) {
        val f = speed.toFloat().coerceIn(0.25f, 4.0f)
        player.playbackParameters = PlaybackParameters(f)
    }

    override fun watchPlayback(onUpdate: (PlaybackUpdate) -> Unit): AutoCloseable {
        watchers.add(onUpdate)
        mainHandler.removeCallbacks(ticker)
        mainHandler.post(ticker)
        return NativeCloser {
            watchers.remove(onUpdate)
            if (watchers.isEmpty()) {
                mainHandler.removeCallbacks(ticker)
            }
        }
    }
}
