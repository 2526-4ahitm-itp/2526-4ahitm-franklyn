package handlers

import (
	"context"
	"log/slog"

	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/common/v1"
	serverv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/server/v1"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ServerInformationService struct {
	logger *slog.Logger
	pool   *pgxpool.Pool
	cfg    *config.Config
}

func NewServerInformationService(logger *slog.Logger, pool *pgxpool.Pool, cfg *config.Config) *ServerInformationService {
	return &ServerInformationService{
		logger,
		pool,
		cfg,
	}
}

func (s *ServerInformationService) GetInformation(ctx context.Context, req *serverv1.GetInformationRequest) (*serverv1.GetInformationResponse, error) {
	var build commonv1.BuildType
	if s.cfg.Dev {
		build = commonv1.BuildType_BUILD_TYPE_DEV
	} else {
		build = commonv1.BuildType_BUILD_TYPE_PRODUCTION
	}
	return &serverv1.GetInformationResponse{
		Information: &commonv1.FranklynServerInformation{
			Version: config.Version,
			Build:   build,
		},
	}, nil
}
