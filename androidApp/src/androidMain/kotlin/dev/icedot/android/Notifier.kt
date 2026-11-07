package dev.icedot.android

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.NetworkType
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import dev.icedot.shared.AndroidKeyValueStore
import dev.icedot.shared.ApiException
import dev.icedot.shared.IcedotApi
import dev.icedot.shared.SessionStore
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * Notifications without a push service: the app asks the server what is new
 * (GET /api/notifications) — every 30 s while it is in the background and
 * still alive, and every ~15 min through WorkManager after the system stopped
 * it. Each event has a stable key and is shown once; one notification per bot.
 */
object Notifier {
    const val EXTRA_BOT_ID = "bot_id"
    private const val CHANNEL = "messages"
    private const val PREFS = "icedot_notify"
    private const val KEY_SEEN = "seen"
    private const val KEY_READY = "ready"
    private const val WORK = "icedot-notify"
    private val lock = Mutex()

    fun schedule(context: Context) {
        val req = PeriodicWorkRequestBuilder<PollWorker>(15, TimeUnit.MINUTES)
            .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
            .build()
        WorkManager.getInstance(context).enqueueUniquePeriodicWork(WORK, ExistingPeriodicWorkPolicy.KEEP, req)
    }

    fun canNotify(context: Context): Boolean =
        Build.VERSION.SDK_INT < 33 ||
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED

    /** Clears everything shown (the user opened the app). */
    fun clearAll(context: Context) = NotificationManagerCompat.from(context).cancelAll()

    fun clearBot(context: Context, botId: String) = NotificationManagerCompat.from(context).cancel(botId, 1)

    /** Asks the server and shows what is new. Safe to call concurrently. */
    suspend fun poll(context: Context) = lock.withLock {
        val session = SessionStore(AndroidKeyValueStore(context))
        val token = session.token ?: return@withLock
        val items = try {
            IcedotApi(session.serverUrl, token).notifications()
        } catch (e: ApiException) {
            return@withLock
        } catch (e: Exception) {
            return@withLock
        }
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val seen = prefs.getString(KEY_SEEN, "").orEmpty().split('\n').filter { it.isNotEmpty() }.toMutableList()
        // First run: everything that is already there counts as seen.
        val ready = prefs.getBoolean(KEY_READY, false)
        val fresh = items.filter { it.key !in seen }
        if (ready && canNotify(context)) {
            ensureChannel(context)
            val nm = NotificationManagerCompat.from(context)
            // One notification per bot: the newest event wins.
            for (item in fresh.groupBy { it.botId }.values.map { it.first() }) {
                val open = Intent(context, MainActivity::class.java)
                    .setFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
                    .putExtra(EXTRA_BOT_ID, item.botId)
                val pi = PendingIntent.getActivity(
                    context, item.botId.hashCode(), open,
                    PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
                )
                val n = NotificationCompat.Builder(context, CHANNEL)
                    .setSmallIcon(R.drawable.ic_notification)
                    .setContentTitle(item.title.ifBlank { item.botName })
                    .setContentText(item.text)
                    .setStyle(NotificationCompat.BigTextStyle().bigText(item.text))
                    .setContentIntent(pi)
                    .setAutoCancel(true)
                    .setCategory(NotificationCompat.CATEGORY_MESSAGE)
                    .setPriority(NotificationCompat.PRIORITY_HIGH)
                    .build()
                try {
                    nm.notify(item.botId, 1, n)
                } catch (e: SecurityException) {
                    // Permission revoked meanwhile.
                }
            }
            // Bots that were read elsewhere: take their notification down.
            val live = items.map { it.botId }.toSet()
            for (sbn in context.getSystemService(NotificationManager::class.java).activeNotifications) {
                if (sbn.tag != null && sbn.tag !in live) nm.cancel(sbn.tag, sbn.id)
            }
        }
        seen.addAll(fresh.map { it.key })
        prefs.edit()
            .putString(KEY_SEEN, seen.takeLast(300).joinToString("\n"))
            .putBoolean(KEY_READY, true)
            .apply()
    }

    private fun ensureChannel(context: Context) {
        val nm = context.getSystemService(NotificationManager::class.java)
        if (nm.getNotificationChannel(CHANNEL) == null) {
            nm.createNotificationChannel(
                NotificationChannel(CHANNEL, "Bot 消息", NotificationManager.IMPORTANCE_HIGH).apply {
                    description = "Bot 回复、定时任务和后台任务完成、需要你确认的操作"
                },
            )
        }
    }
}

class PollWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        Notifier.poll(applicationContext)
        return Result.success()
    }
}
