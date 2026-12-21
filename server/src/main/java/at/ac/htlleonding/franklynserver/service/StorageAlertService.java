package at.ac.htlleonding.franklynserver.service;

import at.ac.htlleonding.franklynserver.config.FranklynConfig;
import at.ac.htlleonding.franklynserver.config.FranklynConfig.Mail.Transport;
import io.quarkus.logging.Log;
import io.quarkus.scheduler.Scheduled;
import jakarta.enterprise.context.ApplicationScoped;
import io.vertx.ext.mail.LoginOption;
import io.vertx.ext.mail.MailConfig;
import io.vertx.ext.mail.MailMessage;
import io.vertx.mutiny.core.Vertx;
import io.vertx.mutiny.ext.mail.MailClient;
import jakarta.inject.Inject;

import java.io.IOException;
import java.net.InetAddress;
import java.nio.file.FileStore;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;

/**
 * Alerts the configured recipients every day while the storage dir is running full, by email through SMTP or
 * Microsoft Graph and through a Discord webhook.
 */
@ApplicationScoped
public class StorageAlertService {

    private static final double PERCENT = 100.0;
    private static final double GB = 1e9;

    @Inject
    FranklynConfig config;

    @Inject
    GraphMailService graphMail;

    @Inject
    DiscordWebhookService discord;

    @Inject
    Vertx vertx;

    @Scheduled(cron = "{franklyn.storage-alert.cron}", timeZone = "Europe/Vienna")
    void checkStorage() {
        List<String> recipients = config.storageAlert().recipients().orElse(List.of());
        boolean useDiscord = config.discord().enabled();
        if (recipients.isEmpty() && !useDiscord) {
            return;
        }

        try {
            FileStore store = Files.getFileStore(Files.createDirectories(Path.of(config.video().storageDir())));
            long total = store.getTotalSpace();
            long free = store.getUsableSpace();
            long usedPercent = Math.round((total - free) * PERCENT / total);

            if (usedPercent < config.storageAlert().warnPercent()) {
                if (!recipients.isEmpty() && useGraph()) {
                    graphMail.refreshAccessToken();
                }
                return;
            }

            boolean critical = usedPercent >= config.storageAlert().criticalPercent();
            String state = critical ? "critically low" : "low";
            String host = InetAddress.getLocalHost().getHostName();
            String text = """
                    Storage on your Franklyn instance is %s.

                    Host: %s
                    Directory: %s
                    Used: %d%% (%.1f GB of %.1f GB)
                    Free: %.1f GB
                    """.formatted(state, host, config.video().storageDir(), usedPercent,
                    (total - free) / GB, total / GB, free / GB);

            String subject = "Franklyn storage " + state + " on " + host;
            Log.warnf("[storage] %d%% used", usedPercent);
            if (!recipients.isEmpty()) {
                try {
                    send(recipients, subject, text);
                    Log.infof("[storage] sent alert to %s", recipients);
                } catch (IOException | RuntimeException e) {
                    Log.errorf(e, "[storage] sending email failed");
                }
            }
            if (useDiscord) {
                try {
                    String webhookUrl = config.discord().webhookUrl()
                            .orElseThrow(() -> new IOException("FRANKLYN_DISCORD_WEBHOOK_URL is not set"));
                    discord.send(webhookUrl, subject, text, critical);
                    Log.info("[storage] sent alert to discord");
                } catch (IOException | RuntimeException e) {
                    Log.errorf(e, "[storage] sending discord alert failed");
                }
            }
        } catch (IOException | RuntimeException e) {
            Log.errorf(e, "[storage] check failed");
        }
    }

    private void send(List<String> recipients, String subject, String text) throws IOException {
        Transport transport = config.mail().transport()
                .orElseThrow(() -> new IOException("FRANKLYN_MAIL_TRANSPORT is not set, use smtp or graph"));
        if (transport == Transport.GRAPH) {
            graphMail.send(recipients, subject, text);
        } else {
            sendSmtp(recipients, subject, text);
        }
    }

    private void sendSmtp(List<String> recipients, String subject, String text) throws IOException {
        FranklynConfig.Smtp smtp = config.smtp();
        MailConfig mailConfig = new MailConfig()
                .setHostname(smtp.host().orElseThrow(() -> new IOException("FRANKLYN_SMTP_HOST is not set")))
                .setPort(smtp.port())
                .setStarttls(smtp.startTls())
                .setSsl(smtp.tls())
                .setLogin(smtp.username().isPresent() ? LoginOption.REQUIRED : LoginOption.DISABLED)
                .setAuthMethods("PLAIN LOGIN")
                .setUsername(smtp.username().orElse(null))
                .setPassword(smtp.password().orElse(null));
        MailMessage message = new MailMessage()
                .setFrom(smtp.from().orElseThrow(() -> new IOException("FRANKLYN_SMTP_FROM is not set")))
                .setTo(recipients)
                .setSubject(subject)
                .setText(text);

        MailClient client = MailClient.create(vertx, mailConfig);
        try {
            client.sendMailAndAwait(message);
        } finally {
            client.closeAndAwait();
        }
    }

    private boolean useGraph() {
        return config.mail().transport().orElse(null) == Transport.GRAPH;
    }
}
