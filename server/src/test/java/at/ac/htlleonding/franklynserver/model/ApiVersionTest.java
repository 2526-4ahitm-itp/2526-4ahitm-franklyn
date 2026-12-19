package at.ac.htlleonding.franklynserver.model;

import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

class ApiVersionTest {

    @Test
    void parse_readsStackAndLevel() {
        assertThat(ApiVersion.parse("2.15")).contains(new ApiVersion(2, 15));
    }

    @Test
    void parse_rejectsMalformedValues() {
        for (String malformed : new String[] {"", "x.x", "1", "1.", ".1", "1.2.3", "-1.0", "1.-1", " 0.1", "0.1 ",
                "0.1\n", "+1.0", "0,1", "١.٢", "99999999999.0"}) {
            assertThat(ApiVersion.parse(malformed)).as(malformed).isEmpty();
        }
    }

    @Test
    void wireValue_roundTripsParse() {
        assertThat(ApiVersion.parse("3.7").map(ApiVersion::wireValue)).contains("3.7");
    }

    @Test
    void negotiate_agreesOnLowerCurrentLevel() {
        assertThat(ApiVersion.negotiate(v(1, 0), v(1, 5), v(1, 2), v(1, 3))).contains(v(1, 3));
        assertThat(ApiVersion.negotiate(v(1, 0), v(1, 2), v(1, 0), v(1, 3))).contains(v(1, 2));
    }

    @Test
    void negotiate_rejectsDifferentStacks() {
        assertThat(ApiVersion.negotiate(v(1, 0), v(1, 1), v(0, 0), v(0, 1))).isEmpty();
        assertThat(ApiVersion.negotiate(v(0, 0), v(1, 1), v(0, 0), v(0, 1))).isEmpty();
    }

    @Test
    void negotiate_rejectsWhenClientIsBelowServerMin() {
        assertThat(ApiVersion.negotiate(v(0, 0), v(0, 1), v(0, 2), v(0, 3))).isEmpty();
    }

    @Test
    void negotiate_rejectsWhenServerIsBelowClientMin() {
        assertThat(ApiVersion.negotiate(v(0, 4), v(0, 5), v(0, 0), v(0, 3))).isEmpty();
    }

    @Test
    void negotiate_acceptsAgreedLevelEqualToRequiredMin() {
        assertThat(ApiVersion.negotiate(v(0, 3), v(0, 5), v(0, 0), v(0, 3))).contains(v(0, 3));
    }

    @Test
    void negotiateWithServer_acceptsCurrentClient() {
        assertThat(ApiVersion.negotiateWithServer("0.0", "0.1")).contains(ApiVersion.CURRENT_API_VERSION);
    }

    @Test
    void negotiateWithServer_treatsMissingFieldsAsLegacyClient() {
        assertThat(ApiVersion.negotiateWithServer(null, null)).contains(new ApiVersion(0, 0));
        assertThat(ApiVersion.negotiateWithServer(null, "0.1")).contains(ApiVersion.CURRENT_API_VERSION);
    }

    @Test
    void negotiateWithServer_rejectsMalformedClientVersions() {
        assertThat(ApiVersion.negotiateWithServer("x.x", "0.1")).isEmpty();
        assertThat(ApiVersion.negotiateWithServer("0.0", "x.x")).isEmpty();
    }

    @Test
    void negotiateWithServer_rejectsOtherStack() {
        assertThat(ApiVersion.negotiateWithServer("1.0", "1.0")).isEmpty();
    }

    private static ApiVersion v(int stack, int level) {
        return new ApiVersion(stack, level);
    }
}
