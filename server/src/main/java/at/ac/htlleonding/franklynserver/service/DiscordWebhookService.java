package at.ac.htlleonding.franklynserver.service;

import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.inject.Inject;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.List;
import java.util.Map;

/**
 * Posts alerts to a Discord channel through a webhook.
 */
@ApplicationScoped
public class DiscordWebhookService {

    private static final int COLOR_WARNING = 0xF0A030;
    private static final int COLOR_CRITICAL = 0xE03030;
    private static final int HTTP_OK_MIN = 200;
    private static final int HTTP_OK_MAX = 299;

    private final HttpClient http = HttpClient.newHttpClient();

    @Inject
    ObjectMapper json;

    public void send(String webhookUrl, String title, String text, boolean critical) throws IOException {
        var embed = Map.of(
                "title", title,
                "description", text,
                "color", critical ? COLOR_CRITICAL : COLOR_WARNING);
        String body = json.writeValueAsString(Map.of("embeds", List.of(embed)));

        HttpRequest request = HttpRequest.newBuilder(URI.create(webhookUrl))
                .timeout(Duration.ofMinutes(1))
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(body))
                .build();
        HttpResponse<String> response;
        try {
            response = http.send(request, HttpResponse.BodyHandlers.ofString());
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IOException(e);
        }
        if (response.statusCode() < HTTP_OK_MIN || response.statusCode() > HTTP_OK_MAX) {
            throw new IOException("discord webhook failed with " + response.statusCode() + ": " + response.body());
        }
    }
}
