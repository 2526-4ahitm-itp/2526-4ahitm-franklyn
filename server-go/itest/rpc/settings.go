package rpc

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/common/v1"
	settingsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/settings/v1"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/settings/v1/settingsv1connect"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/itest/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newExamClient builds an ExamService client against the running test
// server that sends token as a bearer token. An empty token sends no
// Authorization header at all.
func newSettingsClient(tcc *util.TestContextContainer, token string) settingsv1connect.SettingsServiceClient {
	auth := func(next connect.ClientFunc) connect.ClientFunc {
		return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
			if info, ok := connect.CallInfoForClientContext(ctx); ok && token != "" {
				info.RequestHeader().Set("Authorization", "Bearer "+token)
			}
			return next(ctx, spec)
		}
	}

	return settingsv1connect.NewSettingsServiceClient(
		connect.NewClient(connecthttp.NewTransport(http.DefaultClient, tcc.BaseURL), auth),
	)
}

func TestSettings(t *testing.T, tcc *util.TestContextContainer) {
	t.Cleanup(func() { util.TruncateAll(t, tcc) })

	t.Run("unprovisioned settings returns 404", func(t *testing.T) {
		util.TruncateAll(t, tcc)

		client := newSettingsClient(tcc, tcc.KcTeacherAdminToken)

		_, err := client.GetSettings(t.Context(), &settingsv1.GetSettingsRequest{})

		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	})

	t.Run("set settings works", func(t *testing.T) {

		client := newSettingsClient(tcc, tcc.KcTeacherAdminToken)

		settings := commonv1.Settings{
			Language: "en",
			Theme:    commonv1.SettingsTheme_SETTINGS_THEME_DARK,
		}

		res, err := client.SetSettings(t.Context(), &settingsv1.SetSettingsRequest{
			Language: settings.GetLanguage(),
			Theme:    settings.GetTheme(),
		})

		assert.NoError(t, err)

		assert.Equal(t, settings.GetLanguage(), res.GetSettings().GetLanguage())
		assert.Equal(
			t,
			settings.GetTheme(),
			res.GetSettings().GetTheme(),
		)
		assert.NotEmpty(t, res.GetSettings().GetUserId())
	})

	t.Run("settings get after set", func(t *testing.T) {
		util.TruncateAll(t, tcc)

		client := newSettingsClient(tcc, tcc.KcTeacherAdminToken)

		settings := &commonv1.Settings{
			Theme:    commonv1.SettingsTheme_SETTINGS_THEME_LIGHT,
			Language: "de",
		}

		_, err := client.SetSettings(t.Context(), &settingsv1.SetSettingsRequest{
			Theme:    settings.GetTheme(),
			Language: settings.GetLanguage(),
		})

		require.NoError(t, err)

		gotSettings, err := client.GetSettings(t.Context(), &settingsv1.GetSettingsRequest{})

		assert.NoError(t, err)

		assert.Equal(t, settings.GetLanguage(), gotSettings.GetSettings().GetLanguage())
		assert.Equal(
			t,
			settings.GetTheme(),
			gotSettings.GetSettings().GetTheme(),
		)
		assert.NotEmpty(t, gotSettings.GetSettings().GetUserId())

	})
}
