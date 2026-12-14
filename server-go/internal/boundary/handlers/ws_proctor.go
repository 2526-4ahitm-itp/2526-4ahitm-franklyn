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
	BaseClient

	ch chan IProctorMsg
}

func ConstructProctorClient(
	ctx context.Context,
	pool *pgxpool.Pool,
	user *db.FrUser,
	exam *db.FrExam,
) (*ProctorClient, *wsv1.ServerToProctor, error) {
	if err := middleware.RequireRole(ctx, []string{"franklyn-admin"}); *exam.TeacherID != user.ID && err != nil {
		return nil, nil, ErrUnauthorized
	}

	client := &ProctorClient{
		ch: make(chan IProctorMsg),
	}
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
	hub *hub,
	pIO *ProtoIO[
		*wsv1.ProctorToServer,
		*wsv1.ServerToProctor,
	],
	msgs <-chan *wsv1.ProctorToServer,
) error {
	log = log.WithGroup("proctor")
	for {
		select {
		case msg, ok := <-msgs:
			if !ok {
				return nil
			}
			log.Info("message from proctor", "msg", msg)
		case imsg := <-client.ch:
			log.Info("internal message to proctor", "imsg", imsg)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
