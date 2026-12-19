package at.ac.htlleonding.franklynserver.model;

import java.util.Optional;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public record ApiVersion(int stack, int level) {

    public static final ApiVersion MIN_API_VERSION = new ApiVersion(0, 0);
    public static final ApiVersion CURRENT_API_VERSION = new ApiVersion(0, 1);

    private static final ApiVersion LEGACY_API_VERSION = new ApiVersion(0, 0);
    private static final Pattern WIRE_FORMAT = Pattern.compile("(\\d+)\\.(\\d+)");

    public static Optional<ApiVersion> parse(String wireValue) {
        Matcher matcher = WIRE_FORMAT.matcher(wireValue);
        if (!matcher.matches()) {
            return Optional.empty();
        }
        try {
            return Optional.of(new ApiVersion(Integer.parseInt(matcher.group(1)), Integer.parseInt(matcher.group(2))));
        } catch (NumberFormatException outOfIntRange) {
            return Optional.empty();
        }
    }

    public static Optional<ApiVersion> negotiateWithServer(String clientMinWireValue, String clientCurrentWireValue) {
        Optional<ApiVersion> clientMin = clientMinWireValue == null ? Optional.of(LEGACY_API_VERSION)
                : parse(clientMinWireValue);
        Optional<ApiVersion> clientCurrent = clientCurrentWireValue == null ? Optional.of(LEGACY_API_VERSION)
                : parse(clientCurrentWireValue);
        if (clientMin.isEmpty() || clientCurrent.isEmpty()) {
            return Optional.empty();
        }
        return negotiate(clientMin.get(), clientCurrent.get(), MIN_API_VERSION, CURRENT_API_VERSION);
    }

    public static Optional<ApiVersion> negotiate(ApiVersion clientMin, ApiVersion clientCurrent, ApiVersion serverMin,
            ApiVersion serverCurrent) {
        int stack = serverCurrent.stack();
        boolean sameStack = clientMin.stack() == stack && clientCurrent.stack() == stack && serverMin.stack() == stack;
        if (!sameStack) {
            return Optional.empty();
        }
        int agreedLevel = Math.min(clientCurrent.level(), serverCurrent.level());
        int requiredLevel = Math.max(clientMin.level(), serverMin.level());
        if (agreedLevel < requiredLevel) {
            return Optional.empty();
        }
        return Optional.of(new ApiVersion(stack, agreedLevel));
    }

    public String wireValue() {
        return stack + "." + level;
    }
}
