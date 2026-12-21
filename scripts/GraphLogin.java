import com.sun.net.httpserver.HttpServer;

import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.URI;
import java.net.URLDecoder;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.util.Base64;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Collectors;

public class GraphLogin {

    private static final int PORT = 8400;
    private static final String REDIRECT_URI = "http://localhost:" + PORT;
    private static final String SCOPE = "https://graph.microsoft.com/Mail.Send offline_access";

    public static void main(String[] args) throws Exception {
        if (args.length != 2) {
            System.err.println("Usage: java scripts/GraphLogin.java TENANT_ID CLIENT_ID");
            System.exit(2);
        }
        String base = "https://login.microsoftonline.com/" + args[0] + "/oauth2/v2.0";
        String clientId = args[1];
        String verifier = random(64);
        String challenge = Base64.getUrlEncoder().withoutPadding().encodeToString(
                MessageDigest.getInstance("SHA-256").digest(verifier.getBytes(StandardCharsets.US_ASCII)));
        String state = random(16);

        CompletableFuture<Map<String, String>> callback = new CompletableFuture<>();
        HttpServer server = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), PORT), 0);
        server.createContext("/", exchange -> {
            Map<String, String> query = parseQuery(exchange.getRequestURI().getRawQuery());
            if (!query.containsKey("code") && !query.containsKey("error")) {
                exchange.sendResponseHeaders(404, -1);
                exchange.close();
                return;
            }
            byte[] body = (query.containsKey("code") ? "Login received, you can close this tab."
                    : "Login failed: " + query.get("error")).getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "text/plain; charset=utf-8");
            exchange.sendResponseHeaders(200, body.length);
            exchange.getResponseBody().write(body);
            exchange.close();
            callback.complete(query);
        });
        server.start();

        System.out.println();
        System.out.println("Step 1: Open this link in a browser on this machine and sign in with the mailbox that sends the alerts.");
        System.out.println();
        System.out.println(base + "/authorize?" + form(Map.of(
                "client_id", clientId,
                "response_type", "code",
                "redirect_uri", REDIRECT_URI,
                "scope", SCOPE,
                "code_challenge", challenge,
                "code_challenge_method", "S256",
                "state", state,
                "prompt", "select_account")));
        System.out.println();
        System.out.println("Waiting for the sign-in...");

        Map<String, String> result = callback.get();
        server.stop(0);
        if (result.containsKey("error")) {
            fail("Login failed: " + result.get("error") + " - " + result.getOrDefault("error_description", ""));
        }
        if (!state.equals(result.get("state"))) {
            fail("Login failed: state mismatch");
        }

        HttpRequest request = HttpRequest.newBuilder(URI.create(base + "/token"))
                .header("Content-Type", "application/x-www-form-urlencoded")
                .POST(HttpRequest.BodyPublishers.ofString(form(Map.of(
                        "client_id", clientId,
                        "grant_type", "authorization_code",
                        "code", result.get("code"),
                        "redirect_uri", REDIRECT_URI,
                        "code_verifier", verifier,
                        "scope", SCOPE))))
                .build();
        HttpResponse<String> response = HttpClient.newHttpClient().send(request, HttpResponse.BodyHandlers.ofString());
        Matcher token = Pattern.compile("\"refresh_token\"\\s*:\\s*\"([^\"]+)\"").matcher(response.body());
        if (response.statusCode() != 200 || !token.find()) {
            fail("Token request failed with HTTP " + response.statusCode() + ": " + response.body());
        }
        System.out.println();
        System.out.println("Step 2: Signed in. Add this line to the server's environment and keep it secret:");
        System.out.println();
        System.out.println("FRANKLYN_GRAPH_REFRESH_TOKEN=" + token.group(1));
        System.out.println();
    }

    private static String random(int bytes) {
        byte[] value = new byte[bytes];
        new SecureRandom().nextBytes(value);
        return Base64.getUrlEncoder().withoutPadding().encodeToString(value);
    }

    private static String form(Map<String, String> values) {
        return values.entrySet().stream()
                .map(e -> URLEncoder.encode(e.getKey(), StandardCharsets.UTF_8) + "="
                        + URLEncoder.encode(e.getValue(), StandardCharsets.UTF_8))
                .collect(Collectors.joining("&"));
    }

    private static Map<String, String> parseQuery(String rawQuery) {
        Map<String, String> query = new HashMap<>();
        if (rawQuery == null) {
            return query;
        }
        for (String pair : rawQuery.split("&")) {
            String[] parts = pair.split("=", 2);
            query.put(URLDecoder.decode(parts[0], StandardCharsets.UTF_8),
                    parts.length > 1 ? URLDecoder.decode(parts[1], StandardCharsets.UTF_8) : "");
        }
        return query;
    }

    private static void fail(String message) {
        System.err.println();
        System.err.println(message);
        System.exit(1);
    }
}
