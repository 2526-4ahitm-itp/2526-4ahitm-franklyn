package handlers

import (
	"context"
	"log/slog"

	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
	"github.com/google/uuid"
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
	pool *pgxpool.Pool,
	pIO *ProtoIO[
		*wsv1.ProctorToServer,
		*wsv1.ServerToProctor,
	],
	msgs <-chan *wsv1.ProctorToServer,
) error {
	log = log.WithGroup("proctor")

	Hub.lock.RLock()
	sessions := BuildSentinelSessions(&client.exam.ID)

	for e := range Hub.examProctors[client.exam.ID] {
		go func() {
			select {
			case e.ch <- &UpdateSessionsMsg{sessions}:
			case <-ctx.Done():
			}
		}()
	}
	Hub.lock.RUnlock()

	for {
		select {
		case msg, ok := <-msgs:
			if !ok {
				return nil
			}

			switch m := msg.PayloadOneof.(type) {
			case *wsv1.ProctorToServer_SubscribeToSession:
				err := Hub.SubscribeSession(ctx, pool, client, uuid.MustParse(m.SubscribeToSession.GetSessionId().Id))
				if err != nil {
					_ = pIO.WriteMessage(ctx, &wsv1.ServerToProctor{
						PayloadOneof: &wsv1.ServerToProctor_Error{
							Error: &wsv1.Error{
								Code:    7097459,
								Message: err.Error(),
							},
						},
					})
				}
			case *wsv1.ProctorToServer_UnsubscribeFromSession:
				Hub.UnsubscribeSession(client, uuid.MustParse(m.UnsubscribeFromSession.GetSessionId().Id), true)
			case *wsv1.ProctorToServer_Error:
				log.Info("error received from proctor", "error", m.Error.GetCode())
			}
			log.Info("message from proctor", "msg", msg)

		case imsg := <-client.ch:
			log.Info("internal message to proctor", "imsg", imsg)

			switch im := imsg.(type) {
			case *ThumbnailMsg:
				_ = pIO.WriteMessage(ctx, &wsv1.ServerToProctor{
					PayloadOneof: &wsv1.ServerToProctor_Thumbnail{
						Thumbnail: im.frameMsg,
					},
				})
			case *UpdateSessionsMsg:
				_ = pIO.WriteMessage(ctx, &wsv1.ServerToProctor{
					PayloadOneof: &wsv1.ServerToProctor_UpdateSessions{
						UpdateSessions: &wsv1.UpdateSessions{
							Sessions: im.protoSessions,
						},
					},
				})
			}

		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
