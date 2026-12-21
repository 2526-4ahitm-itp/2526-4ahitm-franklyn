package at.ac.htlleonding.franklynserver.service;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.atomic.AtomicReference;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class DiscordWebhookServiceTest {

    private final ObjectMapper json = new ObjectMapper();
    private final AtomicReference<String> received = new AtomicReference<>();
    private HttpServer server;
    private int status;
    private DiscordWebhookService discord;

    @BeforeEach
    void setUp() throws IOException {
        status = 204;
        server = HttpServer.create(new InetSocketAddress("localhost", 0), 0);
        server.createContext("/webhook", exchange -> {
            received.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            exchange.sendResponseHeaders(status, -1);
            exchange.close();
        });
        server.start();
        discord = new DiscordWebhookService();
        discord.json = json;
    }

    @AfterEach
    void tearDown() {
        server.stop(0);
    }

    @Test
    void send_warning_postsEmbedWithWarningColor() throws IOException {
        discord.send(url(), "Franklyn storage low on host", "Used: 80%", false);

        JsonNode embed = json.readTree(received.get()).get("embeds").get(0);
        assertThat(embed.get("title").asText()).isEqualTo("Franklyn storage low on host");
        assertThat(embed.get("description").asText()).isEqualTo("Used: 80%");
        assertThat(embed.get("color").asInt()).isEqualTo(0xF0A030);
    }

    @Test
    void send_critical_postsEmbedWithCriticalColor() throws IOException {
        discord.send(url(), "Franklyn storage critically low on host", "Used: 95%", true);

        assertThat(json.readTree(received.get()).get("embeds").get(0).get("color").asInt()).isEqualTo(0xE03030);
    }

    @Test
    void send_errorResponse_throws() {
        status = 404;

        assertThatThrownBy(() -> discord.send(url(), "title", "text", false))
                .isInstanceOf(IOException.class)
                .hasMessageContaining("404");
    }

    private String url() {
        return "http://localhost:" + server.getAddress().getPort() + "/webhook";
    }
}
