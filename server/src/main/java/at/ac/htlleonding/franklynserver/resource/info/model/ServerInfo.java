package at.ac.htlleonding.franklynserver.resource.info.model;

import org.eclipse.microprofile.graphql.NonNull;

public record ServerInfo(@NonNull String version, @NonNull String minApiVersion, @NonNull String apiVersion) {
}
