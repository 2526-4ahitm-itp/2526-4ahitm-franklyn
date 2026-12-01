package handlers

import (
	"context"
	"log/slog"

	"connectrpc.com/connect/v2"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/common/v1"
	userv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/user/v1"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserService struct {
	logger *slog.Logger
	q      *db.Queries
	pool   *pgxpool.Pool
	cfg    *config.Config
}

func NewUserService(logger *slog.Logger, q *db.Queries, pool *pgxpool.Pool, cfg *config.Config) *UserService {
	return &UserService{logger, q, pool, cfg}
}

func mapDbUserToProtoUser(dbUser *db.FrUser) (*commonv1.User, error) {

	var userType commonv1.UserType
	switch dbUser.Role {
	case db.FrUserTypeTEACHER:
		userType = commonv1.UserType_USER_TYPE_TEACHER
	case db.FrUserTypeSTUDENT:
		userType = commonv1.UserType_USER_TYPE_STUDENT
	default:
		return nil, connect.NewError(connect.CodeInternal, "internal server error")
	}

	return &commonv1.User{
		Id: &commonv1.UUID{
			Id: dbUser.ID.String(),
		},
		PreferredUsername: dbUser.PreferredUsername,
		Email:             dbUser.Email,
		GivenName:         dbUser.GivenName,
		FamilyName:        dbUser.FamilyName,
		Type:              userType,
	}, nil
}

func (s *UserService) GetMe(ctx context.Context, req *userv1.GetMeRequest) (*userv1.GetMeResponse, error) {

	idToken, err := middleware.JwtUser(ctx)

	if err != nil {
		return nil, wrapErr(err, s.logger)
	}

	provisionedUser, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrUser, error) {
		return service.PersistedUser(ctx, q, idToken, s.cfg)
	})

	if err != nil {
		return nil, wrapErr(err, s.logger)
	}

	protoUser, err := mapDbUserToProtoUser(provisionedUser)

	if err != nil {
		return nil, wrapErr(err, s.logger)
	}

	return &userv1.GetMeResponse{
		User: protoUser,
	}, nil
}
