package at.ac.htlleonding.franklynserver.config;

import io.smallrye.config.ConfigMapping;
import io.smallrye.config.WithDefault;
import io.vertx.ext.mail.StartTLSOptions;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;

import java.util.List;
import java.util.Optional;

@ConfigMapping(prefix = "franklyn")
public interface FranklynConfig {

    Pin pin();

    Video video();

    StorageAlert storageAlert();

    Mail mail();

    Smtp smtp();

    Graph graph();

    Discord discord();

    interface Pin {
        @WithDefault("1337")
        int min();

        @WithDefault("4200")
        int max();
    }

    interface Video {
        @WithDefault("/tmp/franklyn-videos")
        String storageDir();

        // 0 or less would move the cutoff to now or into the future and purge recordings of running exams
        @WithDefault("30")
        @Min(1)
        int retentionDays();
    }

    interface StorageAlert {
        String cron();

        Optional<List<String>> recipients();

        @Min(1)
        @Max(100)
        int warnPercent();

        @Min(1)
        @Max(100)
        int criticalPercent();
    }

    interface Mail {
        Optional<Transport> transport();

        enum Transport { SMTP, GRAPH }
    }

    interface Smtp {
        Optional<String> host();

        int port();

        StartTLSOptions startTls();

        boolean tls();

        Optional<String> username();

        Optional<String> password();

        Optional<String> from();
    }

    interface Discord {
        boolean enabled();

        Optional<String> webhookUrl();
    }

    interface Graph {
        Optional<String> tenantId();

        Optional<String> clientId();

        Optional<String> refreshToken();
    }
}
