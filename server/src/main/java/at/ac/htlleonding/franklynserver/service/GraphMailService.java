package at.ac.htlleonding.franklynserver.service;

import at.ac.htlleonding.franklynserver.config.FranklynConfig;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.inject.Inject;

import java.io.IOException;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.attribute.PosixFilePermission;
import java.nio.file.attribute.PosixFilePermissions;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.Set;

/**
 * Sends mail through Microsoft Graph as the mailbox that signed in with scripts/GraphLogin.java.
 */
@ApplicationScoped
public class GraphMailService {

    private static final String SCOPE = "https://graph.microsoft.com/Mail.Send offline_access";
    private static final String SEND_MAIL_URL = "https://graph.microsoft.com/v1.0/me/sendMail";
    private static final int HTTP_ACCEPTED = 202;
    private static final Set<PosixFilePermission> OWNER_ONLY = PosixFilePermissions.fromString("rw-------");

    private final HttpClient http = HttpClient.newHttpClient();

    @Inject
    FranklynConfig config;

    @Inject
    ObjectMapper json;

    public void send(List<String> recipients, String subject, String text) throws IOException {
        var to = recipients.stream().map(address -> Map.of("emailAddress", Map.of("address", address))).toList();
        var message = Map.of(
                "subject", subject,
                "body", Map.of("contentType", "Text", "content", text),
                "toRecipients", to);

        HttpResponse<String> response = post(HttpRequest.newBuilder(URI.create(SEND_MAIL_URL))
                .header("Authorization", "Bearer " + refreshAccessToken())
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(json.writeValueAsString(Map.of("message", message)))));
        if (response.statusCode() != HTTP_ACCEPTED) {
            throw new IOException("sending mail failed: " + response.body());
        }
    }

    String refreshAccessToken() throws IOException {
        FranklynConfig.Graph graph = config.graph();
        String tenantId = graph.tenantId().orElseThrow(() -> new IOException("FRANKLYN_GRAPH_TENANT_ID is not set"));
        String clientId = graph.clientId().orElseThrow(() -> new IOException("FRANKLYN_GRAPH_CLIENT_ID is not set"));
        Path tokenFile = Path.of(config.video().storageDir(), "graph-refresh-token");
        String refreshToken = Files.exists(tokenFile)
                ? Files.readString(tokenFile).strip()
                : graph.refreshToken().orElseThrow(() -> new IOException("FRANKLYN_GRAPH_REFRESH_TOKEN is not set"));

        String form = "grant_type=refresh_token&client_id=" + encode(clientId)
                + "&refresh_token=" + encode(refreshToken) + "&scope=" + encode(SCOPE);
        String tokenUrl = "https://login.microsoftonline.com/" + tenantId + "/oauth2/v2.0/token";
        JsonNode token = json.readTree(post(HttpRequest.newBuilder(URI.create(tokenUrl))
                .header("Content-Type", "application/x-www-form-urlencoded")
                .POST(HttpRequest.BodyPublishers.ofString(form))).body());
        if (!token.has("access_token")) {
            throw new IOException("token refresh failed: " + token.path("error_description").asText());
        }

        if (!Files.exists(tokenFile)) {
            Files.createFile(tokenFile, PosixFilePermissions.asFileAttribute(OWNER_ONLY));
        }
        Files.setPosixFilePermissions(tokenFile, OWNER_ONLY);
        Files.writeString(tokenFile, token.get("refresh_token").asText());
        return token.get("access_token").asText();
    }

    private HttpResponse<String> post(HttpRequest.Builder request) throws IOException {
        try {
            return http.send(request.timeout(Duration.ofMinutes(1)).build(), HttpResponse.BodyHandlers.ofString());
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IOException(e);
        }
    }

    private static String encode(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8);
    }
}
