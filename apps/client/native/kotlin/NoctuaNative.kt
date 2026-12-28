package com.github.heartleo.zlib.apps.client.native_

import android.content.Intent
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import android.view.View
import dev.mygo.Native
import dev.mygo.NativeUnsupportedException

fun makeAppleSwiftUIHost(): AppleSwiftUIHost = throw NativeUnsupportedException()
fun makeNativeOCR(): NativeOCR = throw NativeUnsupportedException()
fun makeNativeAudioPlayer(): NativeAudioPlayer = Narrator()

private class Narrator : NativeAudioPlayer, AutoCloseable {
    private val main = Handler(Looper.getMainLooper())
    private val audio = Native.context.getSystemService(AudioManager::class.java)
    private val attributes = AudioAttributes.Builder()
        .setUsage(AudioAttributes.USAGE_MEDIA)
        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build()
    private val focus = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
        .setAudioAttributes(attributes)
        .setOnAudioFocusChangeListener({ if (it < 0) stop() }, main).build()
    private var ready: Boolean? = null
    private var completion: ((Boolean) -> Unit)? = null
    private var pending: (() -> Unit)? = null
    private var serial = 0L
    private val engine = TextToSpeech(Native.context) { status ->
        main.post {
            ready = status == TextToSpeech.SUCCESS
            pending?.invoke()
            pending = null
        }
    }

    init {
        engine.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
            override fun onStart(id: String) {}
            override fun onDone(id: String) { main.post { finish(id, true) } }
            @Deprecated("Legacy callback")
            override fun onError(id: String) { main.post { finish(id, false) } }
            override fun onError(id: String, code: Int) { main.post { finish(id, false) } }
        })
    }

    override fun speak(text: String, rate: Double, done: (Boolean) -> Unit) {
        stop()
        val id = (++serial).toString()
        completion = done
        val run = {
            if (ready != true || audio.requestAudioFocus(focus) != AudioManager.AUDIOFOCUS_REQUEST_GRANTED) {
                finish(id, false)
            } else {
                engine.setAudioAttributes(attributes)
                engine.setSpeechRate(rate.toFloat().coerceIn(0.5f, 2f))
                if (engine.speak(text, TextToSpeech.QUEUE_FLUSH, null, id) == TextToSpeech.ERROR) {
                    finish(id, false)
                }
            }
        }
        if (ready == null) pending = run else run()
    }

    private fun finish(id: String, success: Boolean) {
        if (id != serial.toString()) return
        val notify = completion ?: return
        completion = null
        audio.abandonAudioFocusRequest(focus)
        notify(success)
    }

    override fun stop() {
        pending = null
        engine.stop()
        finish(serial.toString(), false)
    }

    override fun close() {
        stop()
        engine.shutdown()
    }
}

fun makeNativeShare(): NativeShare = object : NativeShare {
    override fun share(win: View, text: String) {
        val send = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text)
        val chooser = Intent.createChooser(send, null)
        if (Native.activity == null) chooser.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        (Native.activity ?: win.context).startActivity(chooser)
    }
}

fun makeEInkDisplay(): EInkDisplay = object : EInkDisplay {
    override fun lowRefresh(): Boolean {
        val rate = Native.activity?.window?.decorView?.display?.refreshRate ?: 0f
        return (rate > 0 && rate < 30) ||
            Build.MANUFACTURER.lowercase() in setOf("onyx", "boox", "boyue", "bigme", "hanvon") ||
            Native.context.packageManager.hasSystemFeature("android.hardware.eink")
    }
}
