package ai.breno.app.core

import android.content.Context
import android.media.MediaRecorder
import android.os.SystemClock
import java.io.File

/**
 * Push-to-talk recorder: records AAC to a temporary file while the person
 * holds the button. The file is sent to /voice/transcribe and then deleted.
 */
class VoiceRecorder(private val context: Context) {
    private var recorder: MediaRecorder? = null
    private var file: File? = null
    private var startedAt = 0L

    val isRecording: Boolean get() = recorder != null

    /** Caller must hold RECORD_AUDIO. False if the microphone couldn't start. */
    fun start(): Boolean {
        if (recorder != null) return true
        val out = File.createTempFile("voice-", ".m4a", context.cacheDir)
        val r = MediaRecorder(context)
        return try {
            r.setAudioSource(MediaRecorder.AudioSource.VOICE_RECOGNITION)
            r.setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
            r.setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
            r.setAudioChannels(1)
            r.setAudioSamplingRate(16_000)
            r.setAudioEncodingBitRate(64_000)
            r.setOutputFile(out)
            r.prepare()
            r.start()
            recorder = r
            file = out
            startedAt = SystemClock.elapsedRealtime()
            true
        } catch (e: Exception) {
            r.release()
            out.delete()
            false
        }
    }

    /** Stops recording and returns the file, or null if nothing was captured. */
    fun stop(): File? {
        val r = recorder ?: return null
        val out = file
        val duration = SystemClock.elapsedRealtime() - startedAt
        recorder = null
        file = null
        val ok = runCatching { r.stop() }.isSuccess // throws when stopped too soon
        r.release()
        // Ignore accidental taps.
        if (!ok || duration < 500 || out == null) {
            out?.delete()
            return null
        }
        return out
    }
}
