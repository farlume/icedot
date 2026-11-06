package dev.icedot.app

import android.app.Activity
import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import android.view.Gravity
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.widget.FrameLayout
import android.widget.MediaController
import android.widget.TextView
import android.widget.VideoView
import androidx.core.content.FileProvider
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import java.io.File

/** Full-screen in-app player for a video the bot delivered (already downloaded to the cache). */
class VideoActivity : Activity() {
    private var position = 0

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val path = intent.getStringExtra(EXTRA_PATH) ?: return finish()
        val mime = intent.getStringExtra(EXTRA_MIME).orEmpty().ifBlank { "video/mp4" }
        position = savedInstanceState?.getInt("pos") ?: 0

        val root = FrameLayout(this).apply { setBackgroundColor(Color.BLACK) }
        val video = VideoView(this)
        root.addView(video, FrameLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT, Gravity.CENTER))

        fun button(text: String, gravity: Int, onClick: () -> Unit) = TextView(this).apply {
            this.text = text
            setTextColor(Color.WHITE)
            textSize = 16f
            setPadding(48, 36, 48, 36)
            setOnClickListener { onClick() }
            root.addView(this, FrameLayout.LayoutParams(WRAP_CONTENT, WRAP_CONTENT, Gravity.TOP or gravity))
        }
        val close = button("关闭", Gravity.START) { finish() }
        val share = button("分享", Gravity.END) {
            val uri = FileProvider.getUriForFile(this, "$packageName.icedot.files", File(path))
            val send = Intent(Intent.ACTION_SEND).setType(mime).putExtra(Intent.EXTRA_STREAM, uri)
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            startActivity(Intent.createChooser(send, File(path).name))
        }
        ViewCompat.setOnApplyWindowInsetsListener(root) { _, insets ->
            val top = insets.getInsets(WindowInsetsCompat.Type.systemBars()).top
            listOf(close, share).forEach { (it.layoutParams as FrameLayout.LayoutParams).topMargin = top; it.requestLayout() }
            insets
        }
        setContentView(root)

        val controller = MediaController(this).apply { setAnchorView(video) }
        video.setMediaController(controller)
        video.setVideoPath(path)
        video.setOnPreparedListener {
            video.seekTo(position)
            video.start()
            controller.show(2500)
        }
        video.setOnCompletionListener { controller.show(0) }
        this.video = video
    }

    private var video: VideoView? = null

    override fun onPause() {
        super.onPause()
        video?.let { position = it.currentPosition; it.pause() }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putInt("pos", video?.currentPosition ?: position)
    }

    companion object {
        const val EXTRA_PATH = "path"
        const val EXTRA_MIME = "mime"
    }
}
