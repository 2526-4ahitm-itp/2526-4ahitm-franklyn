package handlers

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"connectrpc.com/connect/v2"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/common/v1"
	settingsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/settings/v1"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/util"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SettingsService struct {
	logger *slog.Logger
	q      *db.Queries
	pool   *pgxpool.Pool
	cfg    *config.Config
}

func wrapSettingsErr(e error, log *slog.Logger) error {
	if errors.Is(e, sql.ErrNoRows) {
		return connect.NewError(connect.CodeNotFound, "settings not provisioned yet")
	}

	return wrapErr(e, log)
}

func mapDbSettingsToProtoSettings(dbSettings *db.FrSetting) *commonv1.Settings {
	var theme commonv1.SettingsTheme
	switch dbSettings.Theme {
	case db.FrSettingsThemeDark:
		theme = commonv1.SettingsTheme_SETTINGS_THEME_DARK
	case db.FrSettingsThemeLight:
		theme = commonv1.SettingsTheme_SETTINGS_THEME_LIGHT
	default:
		theme = commonv1.SettingsTheme_SETTINGS_THEME_SYSTEM_UNSPECIFIED
	}

	return &commonv1.Settings{
		UserId: &commonv1.UUID{
			Id: dbSettings.UserID.String(),
		},
		Theme:    theme,
		Language: dbSettings.Language,
	}
}

func validateSetSettingsRequest(req *settingsv1.SetSettingsRequest) (bool, *connect.ErrorDetail, error) {

	p := util.Problems{}

	if req == nil {
		details, err := p.ToBadRequestViolations()
		return false, details, err
	}

	p.Require(req.GetLanguage() != "", "language", "must not be empty")

	details, err := p.ToBadRequestViolations()

	return len(p) == 0, details, err
}

func NewSettingsService(logger *slog.Logger, q *db.Queries, pool *pgxpool.Pool, cfg *config.Config) *SettingsService {
	return &SettingsService{logger, q, pool, cfg}
}

func (s *SettingsService) GetSettings(ctx context.Context, req *settingsv1.GetSettingsRequest) (*settingsv1.GetSettingsResponse, error) {

	idToken, err := middleware.JwtUser(ctx)

	if err != nil {
		return nil, wrapSettingsErr(err, s.logger)
	}

	settings, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrSetting, error) {
		user, err := service.PersistedUser(ctx, q, idToken, s.cfg)

		if err != nil {
			return nil, err
		}

		return q.GetUserSettings(ctx, user.ID)
	})

	if err != nil {
		return nil, wrapErr(err, s.logger)
	}

	return &settingsv1.GetSettingsResponse{
		Settings: mapDbSettingsToProtoSettings(settings),
	}, nil
}

func (s *SettingsService) SetSettings(ctx context.Context, req *settingsv1.SetSettingsRequest) (*settingsv1.SetSettingsResponse, error) {
	ok, errDetails, err := validateSetSettingsRequest(req)

	if !ok {
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad request").
			WithDetail(errDetails)
	}

	if err != nil {
		return nil, wrapSettingsErr(err, s.logger)
	}

	idToken, err := middleware.JwtUser(ctx)

	if err != nil {
		return nil, wrapSettingsErr(err, s.logger)
	}

	settings, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrSetting, error) {
		user, err := service.PersistedUser(ctx, q, idToken, s.cfg)

		if err != nil {
			return nil, err
		}

		var theme db.FrSettingsTheme
		switch req.GetTheme() {
		case commonv1.SettingsTheme_SETTINGS_THEME_DARK:
			theme = db.FrSettingsThemeDark
		case commonv1.SettingsTheme_SETTINGS_THEME_LIGHT:
			theme = db.FrSettingsThemeLight
		default:
			theme = db.FrSettingsThemeSystem
		}

		return q.ProvisionSettings(ctx, db.ProvisionSettingsParams{
			UserID:   user.ID,
			Theme:    theme,
			Language: req.GetLanguage(),
		})
	})

	if err != nil {
		return nil, wrapSettingsErr(err, s.logger)
	}

	return &settingsv1.SetSettingsResponse{
		Settings: mapDbSettingsToProtoSettings(settings),
	}, nil
}
