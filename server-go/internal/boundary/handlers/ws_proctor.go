package handlers

import (
	"context"
	"log/slog"

	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProctorClient struct {
	*BaseClient
}

func ConstructProctorClient(
	ctx context.Context,
	pool *pgxpool.Pool,
	user *db.FrUser,
	exam *db.FrExam,
) (*ProctorClient, *wsv1.ServerToProctor, error) {
	if err := middleware.RequireRole(ctx, []string{"franklyn-admin"}); exam.TeacherID.ID() != user.ID.ID() && err != nil {
		return nil, nil, ErrUnauthorized
	}

	client := &ProctorClient{}
	answer := &wsv1.ServerToProctor{}

	answer.SetRegisterApproveProctor(&wsv1.RegisterApproveProctor{
		Exam: mapDbExamToProtoExam(exam),
	})

	return client, answer, nil
}

func HandleProctorClient(
	ctx context.Context,
	log *slog.Logger,
	client *ProctorClient,
	hub *Hub,
	pIO *ProtoIO[
		*wsv1.ProctorToServer,
		*wsv1.ServerToProctor,
	],
	msgs <-chan *wsv1.ProctorToServer,
) error {
	return nil
}
