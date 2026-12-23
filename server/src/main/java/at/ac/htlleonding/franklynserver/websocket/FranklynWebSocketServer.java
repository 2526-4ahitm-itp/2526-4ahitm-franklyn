package at.ac.htlleonding.franklynserver.websocket;

import at.ac.htlleonding.franklynserver.cache.Cache;
import at.ac.htlleonding.franklynserver.cache.FrameListener;
import at.ac.htlleonding.franklynserver.cache.FrameStore;
import at.ac.htlleonding.franklynserver.config.FranklynConfig;
import at.ac.htlleonding.franklynserver.model.*;
import at.ac.htlleonding.franklynserver.oidc.OidcUserService;
import at.ac.htlleonding.franklynserver.repository.user.model.User;
import at.ac.htlleonding.franklynserver.repository.user.model.UserRole;
import at.ac.htlleonding.franklynserver.repository.exam.ExamDao;
import at.ac.htlleonding.franklynserver.repository.exam.ExamSessionDao;

import com.fasterxml.jackson.databind.ObjectMapper;
import io.quarkus.logging.Log;
import io.quarkus.scheduler.Scheduled;
import io.quarkus.security.identity.SecurityIdentity;
import io.quarkus.security.runtime.QuarkusSecurityIdentity;
import io.quarkus.websockets.next.*;
import io.smallrye.jwt.auth.principal.JWTParser;
import io.smallrye.jwt.auth.principal.ParseException;
import io.vertx.core.buffer.Buffer;
import jakarta.inject.Inject;
import org.eclipse.microprofile.jwt.JsonWebToken;

import java.time.Duration;
import java.time.Instant;
import java.util.*;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicInteger;

@WebSocket(path = "/ws/{service}")
public class FranklynWebSocketServer {

    private static final String SERVICE_SENTINEL = "sentinel";
    private static final String SERVICE_PROCTOR = "proctor";
    private static final String ROLE_STUDENT = "student";
    private static final String ROLE_TEACHER = "teacher";
    private static final String ROLE_ADMIN = "franklyn-admin";

    private static final int MAX_INFLIGHT_FRAMES_PER_SENTINEL = 2;
    private static final Duration STALE_CONNECTION_TIMEOUT = Duration.ofSeconds(45);

    @Inject
    ObjectMapper objectMapper;

    @Inject
    Cache frameCache;

    @Inject
    FrameStore frameStore;

    @Inject
    ExamDao examDao;

    @Inject
    ExamSessionDao examSessionDao;

    @Inject
    OidcUserService oidcUserService;

    @Inject
    FranklynConfig config;

    @Inject
    JWTParser jwtParser;

    @Inject
    OpenConnections openConnections;

    private final Map<String, WebSocketConnection> sentinelConnections = new ConcurrentHashMap<>();
    private final Map<String, String> sentinelNames = new ConcurrentHashMap<>();
    private final Map<String, Integer> sentinelPins = new ConcurrentHashMap<>();
    private final Map<String, WebSocketConnection> proctorConnections = new ConcurrentHashMap<>();
    private final Map<String, Integer> proctorPinFilters = new ConcurrentHashMap<>();
    private final Map<String, AuthenticatedUser> authenticatedSessions = new ConcurrentHashMap<>();

    private final Map<String, Set<FrameListener>> proctorListeners = new ConcurrentHashMap<>();
    private final Map<WebSocketConnection, String> proctorSentinelReverse = new ConcurrentHashMap<>();
    private final Map<String, AtomicInteger> inflightFrames = new ConcurrentHashMap<>();
    private final Map<String, Instant> lastSeen = new ConcurrentHashMap<>();

    // New Connection
    @OnOpen
    public void onOpen(WebSocketConnection connection) {
        String service = connection.pathParam("service");
        Log.infof("New connection as: %s (ID: %s)", service, connection.id());
        lastSeen.put(connection.id(), Instant.now());
    }

    @OnPongMessage
    public void onPong(Buffer data, WebSocketConnection connection) {
        lastSeen.put(connection.id(), Instant.now());
    }

    @Scheduled(every = "5s", concurrentExecution = Scheduled.ConcurrentExecution.SKIP)
    void closeStaleConnections() {
        Instant cutoff = Instant.now().minus(STALE_CONNECTION_TIMEOUT);
        for (WebSocketConnection connection : openConnections) {
            Instant seen = lastSeen.get(connection.id());
            if (seen != null && seen.isBefore(cutoff)) {
                Log.warnf("Closing stale %s connection %s", connection.pathParam("service"), connection.id());
                onClose(connection);
                connection.close().subscribe().with(success -> {
                }, failure -> Log.debugf("Failed to close stale connection %s: %s", connection.id(),
                        failure.getMessage()));
            }
        }
    }

    // Routes incoming messages to appropriate franklyn-service
    @OnTextMessage
    public void onMessage(String jsonMessage, WebSocketConnection connection) {
        String service = connection.pathParam("service");
        lastSeen.put(connection.id(), Instant.now());
        try {
            WsMessage msg = objectMapper.readValue(jsonMessage, WsMessage.class);

            if (SERVICE_SENTINEL.equals(service)) {
                handleSentinelMessage(msg, connection);
            } else if (SERVICE_PROCTOR.equals(service)) {
                handleProctorMessage(msg, connection);
            }
        } catch (Exception e) {
            Log.error("JSON Error: " + e.getMessage());
        }
    }

    // Processes sentinel registration and frames
    private void handleSentinelMessage(WsMessage msg, WebSocketConnection connection) throws Exception {
        switch (msg.type()) {
            case "sentinel.register":
                if (isConnectionAuthenticated(connection)) {
                    return;
                }

                SentinelRegisterPayload registerPayload = objectMapper.convertValue(msg.payload(),
                        SentinelRegisterPayload.class);
                if (registerPayload == null) {
                    rejectRegistration(connection, RejectCode.INVALID_PAYLOAD, "Invalid registration payload");
                    break;
                }
                Optional<ApiVersion> sentinelApiVersion = ApiVersion.negotiateWithServer(
                        registerPayload.minApiVersion(), registerPayload.apiVersion());
                if (sentinelApiVersion.isEmpty()) {
                    rejectRegistration(connection, RejectCode.INCOMPATIBLE_API_VERSION,
                            incompatibleApiVersionReason(registerPayload.minApiVersion(), registerPayload.apiVersion()));
                    break;
                }
                int pin = registerPayload.pin();
                AuthenticatedUser authenticatedUser;
                try {
                    authenticatedUser = authenticate(registerPayload.auth());
                } catch (WebSocketException e) {
                    rejectRegistration(connection, RejectCode.AUTH_INVALID, e.getMessage());
                    break;
                }

                if (!authenticatedUser.hasAnyRoleOrUnknown(ROLE_STUDENT, ROLE_TEACHER, ROLE_ADMIN)) {
                    rejectRegistration(connection, RejectCode.INSUFFICIENT_PERMISSIONS,
                            "Insufficient permissions for sentinel");
                    break;
                }

                if (pin < config.pin().min() || pin > config.pin().max()) {
                    rejectRegistration(connection, RejectCode.PIN_OUT_OF_RANGE,
                            "PIN must be between " + config.pin().min() + " and " + config.pin().max());
                    break;
                }

                if (examDao.findByPin(pin).isEmpty()) {
                    rejectRegistration(connection, RejectCode.EXAM_NOT_FOUND, "No Exam found with this pin");
                    break;
                }

                authenticatedSessions.put(connection.id(), authenticatedUser);

                String sentinelId = UUID.randomUUID().toString();
                sentinelConnections.put(sentinelId, connection);
                sentinelPins.put(sentinelId, pin);

                String name = authenticatedUser.fullName();
                sentinelNames.put(sentinelId, name);

                examDao.findByPin(pin).ifPresent(exam -> {
                    try {
                        User user = oidcUserService.resolveUser(authenticatedUser.jwt());
                        UUID newSentinelUuid = UUID.fromString(sentinelId);
                        examSessionDao.insert(user.id(), newSentinelUuid, exam.id());
                    } catch (Exception e) {
                        Log.warnf("Failed to persist exam session for student %s: %s",
                                authenticatedUser.subject(), e.getMessage());
                    }
                });

                sendJson(connection, "server.registration.ack",
                        new SentinelAckPayload(sentinelId, sentinelApiVersion.get().wireValue()));
                broadcastSentinelList();
                break;

            case "sentinel.frame":
                if (!ensureAuthenticated(connection)) {
                    break;
                }
                processIncomingFrames(msg);
                break;

            default:
                throw new WebSocketException(String.format("Invalid sentinel message '%s'", msg.type()));
        }
    }

    // Processes proctor registration and subscriptions
    private void handleProctorMessage(WsMessage msg, WebSocketConnection connection) throws Exception {
        String proctorId = connection.id();

        switch (msg.type()) {
            case "proctor.register":
                if (isConnectionAuthenticated(connection)) {
                    return;
                }

                ProctorRegisterPayload proctorRegisterPayload = objectMapper.convertValue(msg.payload(),
                        ProctorRegisterPayload.class);
                String proctorAuthToken = proctorRegisterPayload != null ? proctorRegisterPayload.auth() : null;
                if (proctorAuthToken == null || proctorAuthToken.isBlank()) {
                    rejectRegistration(connection, RejectCode.INVALID_PAYLOAD, "Invalid registration payload");
                    break;
                }
                Optional<ApiVersion> proctorApiVersion = ApiVersion.negotiateWithServer(
                        proctorRegisterPayload.minApiVersion(), proctorRegisterPayload.apiVersion());
                if (proctorApiVersion.isEmpty()) {
                    rejectRegistration(connection, RejectCode.INCOMPATIBLE_API_VERSION, incompatibleApiVersionReason(
                            proctorRegisterPayload.minApiVersion(), proctorRegisterPayload.apiVersion()));
                    break;
                }
                AuthenticatedUser authenticatedUser;
                try {
                    authenticatedUser = authenticate(proctorAuthToken);
                } catch (WebSocketException e) {
                    rejectRegistration(connection, RejectCode.AUTH_INVALID, e.getMessage());
                    break;
                }

                if (!authenticatedUser.hasAnyRoleOrUnknown(ROLE_TEACHER, ROLE_ADMIN)) {
                    rejectRegistration(connection, RejectCode.INSUFFICIENT_PERMISSIONS,
                            "Insufficient permissions for proctor");
                    break;
                }

                authenticatedSessions.put(connection.id(), authenticatedUser);
                proctorConnections.put(proctorId, connection);
                sendJson(connection, "server.registration.ack",
                        new RegistrationAckPayload(proctorId, proctorApiVersion.get().wireValue()));
                sendCurrentSentinelList(connection);
                break;

            case "proctor.set-pin":
                if (!ensureAuthenticated(connection)) {
                    break;
                }
                SetPinPayload setPinPayload = objectMapper.convertValue(msg.payload(), SetPinPayload.class);
                Integer proctorPin = setPinPayload.pin();
                if (proctorPin != null && proctorPin >= config.pin().min() && proctorPin <= config.pin().max()) {
                    proctorPinFilters.put(proctorId, proctorPin);
                    sendCurrentSentinelList(connection);
                }
                break;

            case "proctor.subscribe":
                if (!ensureAuthenticated(connection)) {
                    break;
                }
                String sentinelIdToSubscribe = getSentinelIdFromPayload(msg.payload());

                if (sentinelIdToSubscribe != null) {
                    Integer pinFilter = proctorPinFilters.get(proctorId);
                    Integer sentinelPin = sentinelPins.get(sentinelIdToSubscribe);

                    if (pinFilter == null || !pinFilter.equals(sentinelPin)) {
                        Log.warnf("Proctor %s attempted to subscribe to sentinel %s with non-matching PIN", proctorId,
                                sentinelIdToSubscribe);
                        break;
                    }

                    UUID sentinelUuid = UUID.fromString(sentinelIdToSubscribe);
                    sendCachedFrameToProctor(connection, sentinelUuid);

                    FrameListener listener = new FrameListener(sentinelUuid, frame -> sendFrame(connection, frame));

                    frameCache.registerOnFrame(listener);
                    proctorListeners.computeIfAbsent(proctorId, k -> ConcurrentHashMap.newKeySet()).add(listener);
                    proctorSentinelReverse.put(connection, sentinelIdToSubscribe);
                }
                break;

            case "proctor.revoke-subscription":
                if (!ensureAuthenticated(connection)) {
                    break;
                }
                String sentinelIdToUnsubscribe = getSentinelIdFromPayload(msg.payload());

                if (sentinelIdToUnsubscribe != null) {
                    UUID sentinelUuid = UUID.fromString(sentinelIdToUnsubscribe);
                    Set<FrameListener> listeners = proctorListeners.get(proctorId);
                    if (listeners != null) {
                        listeners.removeIf(listener -> {
                            if (listener.sentinelId().equals(sentinelUuid)) {
                                frameCache.unregisterOnFrame(listener);
                                return true;
                            }
                            return false;
                        });
                    }
                    proctorSentinelReverse.remove(connection);
                }
                break;

            case "proctor.set-profile":
                if (!ensureAuthenticated(connection)) {
                    break;
                }
                SetProfilePayload setProfilePayload = objectMapper.convertValue(msg.payload(), SetProfilePayload.class);
                String targetSentinelId = setProfilePayload.sentinelId();
                String profile = setProfilePayload.profile();

                if (targetSentinelId != null && profile != null) {
                    WebSocketConnection sentinelConnection = sentinelConnections.get(targetSentinelId);
                    if (sentinelConnection != null) {
                        int maxSidePx = profileToMaxSidePx(profile);
                        sendJson(sentinelConnection, "server.set-resolution", new SetResolutionPayload(maxSidePx));
                        Log.infof("Sent set-resolution to sentinel %s with maxSidePx=%d (profile=%s)", targetSentinelId,
                                maxSidePx, profile);
                    } else {
                        Log.warnf("Sentinel %s not found for set-profile request", targetSentinelId);
                    }
                }
                break;

            default:
                connection.closeAndAwait();
                throw new WebSocketException(String.format("Invalid proctor message '%s'", msg.type()));
        }
    }

    private int profileToMaxSidePx(String profile) {
        return Profiles.stringify(profile).getMaxSidePx();
    }

    private void processIncomingFrames(WsMessage sentinelFrameMsg) {
        FramesPayload framesPayload = objectMapper.convertValue(sentinelFrameMsg.payload(), FramesPayload.class);
        for (Frame frame : framesPayload.frames()) {
            UUID sentinelId = UUID.fromString(frame.sentinelId());
            frameCache.saveFrame(frame, sentinelId);
            frameStore.store(sentinelId, frame);
        }
    }

    private void sendCachedFrameToProctor(WebSocketConnection connection, UUID sentinelId) {
        frameCache.getFrame(sentinelId).ifPresent(frame -> sendFrame(connection, frame));
    }

    private static String inflightKey(String connectionId, String sentinelId) {
        return connectionId + '|' + sentinelId;
    }

    private void sendFrame(WebSocketConnection connection, Frame frame) {
        AtomicInteger inflight = inflightFrames.computeIfAbsent(inflightKey(connection.id(), frame.sentinelId()),
                id -> new AtomicInteger());
        int current;
        do {
            current = inflight.get();
            if (current >= MAX_INFLIGHT_FRAMES_PER_SENTINEL) {
                return;
            }
        } while (!inflight.compareAndSet(current, current + 1));
        try {
            WsMessage msg = new WsMessage("server.frame", Instant.now().getEpochSecond(),
                    new FramesPayload(List.of(frame)));
            connection.sendText(objectMapper.writeValueAsString(msg)).subscribe().with(
                    success -> inflight.decrementAndGet(), failure -> {
                        inflight.decrementAndGet();
                        Log.debugf("Dropped frame for connection %s: %s", connection.id(), failure.getMessage());
                    });
        } catch (Exception e) {
            inflight.decrementAndGet();
            Log.errorf("Failed to serialize frame for connection %s: %s", connection.id(), e.getMessage());
        }
    }

    @OnClose
    public void onClose(WebSocketConnection connection) {
        String connectionId = connection.id();

        // Cleanup Proctor
        proctorConnections.remove(connectionId);
        proctorPinFilters.remove(connectionId);
        inflightFrames.keySet().removeIf(key -> key.startsWith(connectionId + '|'));
        Set<FrameListener> listeners = proctorListeners.remove(connectionId);
        if (listeners != null) {
            listeners.forEach(frameCache::unregisterOnFrame);
        }
        proctorSentinelReverse.remove(connection);
        authenticatedSessions.remove(connectionId);
        lastSeen.remove(connectionId);

        // Cleanup Sentinels
        sentinelConnections.entrySet().removeIf(entry -> {
            if (entry.getValue().equals(connection)) {
                sentinelNames.remove(entry.getKey());
                sentinelPins.remove(entry.getKey());
                frameCache.removeSentinel(UUID.fromString(entry.getKey()));
                return true;
            }
            return false;
        });

        broadcastSentinelList();
    }

    private void sendJson(WebSocketConnection connection, String type, Object payload) {
        try {
            WsMessage msg = new WsMessage(type, Instant.now().getEpochSecond(), payload);
            connection.sendText(objectMapper.writeValueAsString(msg)).subscribe().with(success -> {
            }, failure -> Log.errorf("Failed to send JSON message: %s", failure.getMessage()));
        } catch (Exception e) {
            Log.errorf("Failed to send JSON message: %s", e.getMessage());
        }
    }

    private List<SentinelInfo> buildSentinelInfoList(Integer pinFilter) {
        return sentinelConnections.entrySet().stream().filter(entry -> {
            if (pinFilter == null)
                return false;
            Integer sentinelPin = sentinelPins.get(entry.getKey());
            return pinFilter.equals(sentinelPin);
        }).map(entry -> new SentinelInfo(entry.getKey(), sentinelNames.getOrDefault(entry.getKey(), ""))).toList();
    }

    private void broadcastSentinelList() {
        proctorConnections.forEach((proctorId, conn) -> {
            Integer pinFilter = proctorPinFilters.get(proctorId);
            UpdateSentinelsPayload payload = new UpdateSentinelsPayload(buildSentinelInfoList(pinFilter));
            sendJson(conn, "server.update-sentinels", payload);
        });
    }

    private void sendCurrentSentinelList(WebSocketConnection connection) {
        String proctorId = connection.id();
        Integer pinFilter = proctorPinFilters.get(proctorId);
        UpdateSentinelsPayload payload = new UpdateSentinelsPayload(buildSentinelInfoList(pinFilter));
        sendJson(connection, "server.update-sentinels", payload);
    }

    private String getSentinelIdFromPayload(Object payload) {
        if (payload instanceof Map<?, ?> map) {
            Object sentinelId = map.get("sentinelId");
            return sentinelId != null ? sentinelId.toString() : null;
        }
        return null;
    }

    private boolean isConnectionAuthenticated(WebSocketConnection connection) {
        return authenticatedSessions.containsKey(connection.id());
    }

    private boolean ensureAuthenticated(WebSocketConnection connection) {
        if (isConnectionAuthenticated(connection)) {
            return true;
        }
        connection.closeAndAwait();
        return false;
    }

    private String incompatibleApiVersionReason(String clientMinApiVersion, String clientApiVersion) {
        return String.format("Incompatible API version: client supports %s to %s, server supports %s to %s",
                clientMinApiVersion, clientApiVersion, ApiVersion.MIN_API_VERSION.wireValue(),
                ApiVersion.CURRENT_API_VERSION.wireValue());
    }

    private void rejectRegistration(WebSocketConnection connection, RejectCode code, String reason) {
        Log.warnf("Rejecting %s connection %s: %s", connection.pathParam("service"), connection.id(), reason);
        sendJson(connection, "server.registration.reject", new RegistrationRejectPayload(code, reason));
        try {
            connection.closeAndAwait();
        } catch (Exception e) {
            Log.debugf("Ignoring websocket close failure for %s: %s", connection.id(), e.getMessage());
        }
    }

    private AuthenticatedUser authenticate(String authToken) {
        if (authToken == null || authToken.isBlank()) {
            throw new WebSocketException("Missing auth token");
        }

        try {
            JsonWebToken jwt = jwtParser.parse(authToken);
            Set<String> roles = collectRoles(jwt.getGroups(), jwt.getClaim("realm_access"));
            String ldapEntryDn = jwt.getClaim("distinguished_name");
            UserRole.fromDistinguishedName(ldapEntryDn).ifPresent(role -> roles.add(normalizeRole(role.name())));

            SecurityIdentity identity = QuarkusSecurityIdentity.builder().setPrincipal(jwt).addRoles(roles).build();

            String subject = identity.getPrincipal().getName();
            if (subject == null || subject.isBlank()) {
                throw new IllegalStateException("Missing 'sub' claim in JWT");
            }

            return new AuthenticatedUser(subject, jwt.getClaim("given_name"), jwt.getClaim("family_name"),
                    identity.getRoles(), jwt);
        } catch (ParseException jwtError) {
            Log.warnf("JWT validation failed: %s", jwtError.getMessage());
            throw new WebSocketException("Invalid auth token", jwtError);
        } catch (Exception validationError) {
            Log.warnf("JWT claims extraction failed: %s", validationError.getMessage());
            throw new WebSocketException("Invalid auth token", validationError);
        }
    }

    private Set<String> collectRoles(Object groupsClaim, Object realmAccessClaim) {
        Set<String> roles = new HashSet<>();
        extractStringCollection(groupsClaim).stream().map(this::normalizeRole).forEach(roles::add);
        extractRolesFromAccessClaim(realmAccessClaim).stream().map(this::normalizeRole).forEach(roles::add);

        return roles;
    }

    private Set<String> extractRolesFromAccessClaim(Object accessClaim) {
        if (accessClaim instanceof Map<?, ?> map) {
            return extractStringCollection(map.get("roles"));
        }
        return Collections.emptySet();
    }

    private String normalizeRole(String role) {
        String normalized = role.trim().toLowerCase(Locale.ROOT);
        return switch (normalized) {
            case "students" -> ROLE_STUDENT;
            case "teachers" -> ROLE_TEACHER;
            case "franklyn_admin" -> ROLE_ADMIN;
            default -> normalized;
        };
    }

    private Set<String> extractStringCollection(Object claim) {
        if (claim instanceof Collection<?> collection) {
            return collection.stream().filter(Objects::nonNull).map(Object::toString).collect(HashSet::new, Set::add,
                    Set::addAll);
        }
        return Collections.emptySet();
    }

    private record AuthenticatedUser(String subject, String givenName, String familyName, Set<String> roles,
                                     JsonWebToken jwt) {
        private String fullName() {
            return ((givenName != null ? givenName : "") + " " + (familyName != null ? familyName : "")).trim();
        }

        private boolean hasAnyRoleOrUnknown(String... requiredRoles) {
            if (roles.isEmpty()) {
                return true;
            }
            for (String role : requiredRoles) {
                if (roles.contains(role)) {
                    return true;
                }
            }
            return false;
        }
    }
}
