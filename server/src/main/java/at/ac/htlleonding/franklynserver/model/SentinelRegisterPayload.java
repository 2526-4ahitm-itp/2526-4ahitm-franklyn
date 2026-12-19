package at.ac.htlleonding.franklynserver.model;

public record SentinelRegisterPayload(int pin, String auth, String minApiVersion, String apiVersion) {
}
