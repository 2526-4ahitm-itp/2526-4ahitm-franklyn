package at.ac.htlleonding.franklynserver.resource.info;

import org.eclipse.microprofile.config.inject.ConfigProperty;
import org.eclipse.microprofile.graphql.GraphQLApi;
import org.eclipse.microprofile.graphql.NonNull;
import org.eclipse.microprofile.graphql.Query;

import at.ac.htlleonding.franklynserver.model.ApiVersion;
import at.ac.htlleonding.franklynserver.resource.info.model.ServerInfo;
import jakarta.annotation.security.RolesAllowed;
import jakarta.enterprise.context.ApplicationScoped;

@GraphQLApi
@ApplicationScoped
@RolesAllowed({"teacher", "franklyn-admin"})
public class ServerInfoResource {

    // Defaults to the Maven project version, which the Nix build sets via -Drevision.
    @ConfigProperty(name = "quarkus.application.version")
    String version;

    @Query
    public @NonNull ServerInfo serverInfo() {
        return new ServerInfo(version, ApiVersion.MIN_API_VERSION.wireValue(),
                ApiVersion.CURRENT_API_VERSION.wireValue());
    }
}
