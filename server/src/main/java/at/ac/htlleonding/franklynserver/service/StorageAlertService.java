package at.ac.htlleonding.franklynserver.service;

import at.ac.htlleonding.franklynserver.config.FranklynConfig;
import io.quarkus.logging.Log;
import io.quarkus.mailer.Mail;
import io.quarkus.mailer.Mailer;
import io.quarkus.scheduler.Scheduled;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.inject.Inject;

import java.io.IOException;
import java.net.InetAddress;
import java.nio.file.FileStore;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;

/**
 * Mails the configured recipients every day while the storage dir is running full, through Microsoft Graph if its
 * app is configured and through SMTP otherwise.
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
    Mailer mailer;

    @Scheduled(cron = "{franklyn.storage-alert.cron}", timeZone = "Europe/Vienna")
    void checkStorage() {
        List<String> recipients = config.storageAlert().recipients().orElse(List.of());
        if (recipients.isEmpty()) {
            return;
        }

        try {
            FileStore store = Files.getFileStore(Files.createDirectories(Path.of(config.video().storageDir())));
            long total = store.getTotalSpace();
            long free = store.getUsableSpace();
            long usedPercent = Math.round((total - free) * PERCENT / total);

            if (usedPercent < config.storageAlert().warnPercent()) {
                if (useGraph()) {
                    graphMail.refreshAccessToken();
                }
                return;
            }

            String state = usedPercent >= config.storageAlert().criticalPercent() ? "critically low" : "low";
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
            if (useGraph()) {
                graphMail.send(recipients, subject, text);
            } else {
                mailer.send(new Mail().setTo(recipients).setSubject(subject).setText(text));
            }
            Log.infof("[storage] %d%% used, sent alert to %s", usedPercent, recipients);
        } catch (IOException | RuntimeException e) {
            Log.errorf(e, "[storage] check failed");
        }
    }

    private boolean useGraph() {
        return config.graph().clientId().isPresent();
    }
}
