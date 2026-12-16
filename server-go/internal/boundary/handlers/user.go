package handlers

import (
	"context"
	"log/slog"

	"connectrpc.com/connect/v2"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/service"
	commonv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/common/v1"
	userv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/user/v1"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserService struct {
	log  *slog.Logger
	pool *pgxpool.Pool
	cfg  *config.Config
}

func NewUserService(logger *slog.Logger, pool *pgxpool.Pool, cfg *config.Config) *UserService {
	return &UserService{logger, pool, cfg}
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
		return nil, wrapErr(err, s.log)
	}

	provisionedUser, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrUser, error) {
		return service.PersistedUser(ctx, q, idToken, s.cfg)
	})

	if err != nil {
		return nil, wrapErr(err, s.log)
	}

	protoUser, err := mapDbUserToProtoUser(provisionedUser)

	if err != nil {
		return nil, wrapErr(err, s.log)
	}

	return &userv1.GetMeResponse{
		User: protoUser,
	}, nil
}

func (s *UserService) GetUser(ctx context.Context, req *userv1.GetUserRequest) (*userv1.GetUserResponse, error) {
	requestUser, err := middleware.User(ctx)
	if err != nil {
		return nil, wrapErr(err, s.log)
	}

	if middleware.RequireUserType(requestUser, db.FrUserTypeTEACHER) != nil &&
		middleware.RequireRole(ctx, []string{"franklyn-admin"}) != nil {
		return nil, connect.NewError(
			connect.CodePermissionDenied,
			"only teachers or admins are allowed to view any users data",
		)
	}

	user, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrUser, error) {
		return q.FindUserByID(ctx, uuid.MustParse(req.GetId().GetId()))
	})

	if err != nil {
		return nil, wrapErr(err, s.log)
	}

	protoUser, err := mapDbUserToProtoUser(user)

	if err != nil {
		return nil, wrapErr(err, s.log)
	}

	return &userv1.GetUserResponse{
		User: protoUser,
	}, nil
}
