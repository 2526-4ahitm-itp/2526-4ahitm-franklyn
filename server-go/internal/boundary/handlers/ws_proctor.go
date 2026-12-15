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

// HandleProctorClient must never call Hub.lock.Lock() or Hub.lock.RLock().
// These methods are reserved for sepcific functions
func HandleProctorClient(
	ctx context.Context,
	cancel context.CancelFunc,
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

	CollectAndBroadcastSentinelSessions(ctx, client.exam.ID)

	for {
		select {
		case msg, ok := <-msgs:
			if !ok {
				return nil
			}

			switch m := msg.PayloadOneof.(type) {
			case *wsv1.ProctorToServer_SubscribeToSession:
				// TODO: MustParse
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
				// TODO: MustParse
				Hub.UnsubscribeSession(client, uuid.MustParse(m.UnsubscribeFromSession.GetSessionId().Id), true)
			case *wsv1.ProctorToServer_Error:
				log.Info("error received from proctor", "error", m.Error.GetCode())
			}

		case imsg := <-client.ch:
			log.Info("internal message to proctor", "imsg", imsg)

			switch im := imsg.(type) {
			case *ThumbnailMsg:
				_ = pIO.WriteMessage(ctx, &wsv1.ServerToProctor{
					PayloadOneof: &wsv1.ServerToProctor_Thumbnail{
						Thumbnail: im.FrameMsg,
					},
				})
			case *UpdateSessionsMsg:
				_ = pIO.WriteMessage(ctx, &wsv1.ServerToProctor{
					PayloadOneof: &wsv1.ServerToProctor_UpdateSessions{
						UpdateSessions: &wsv1.UpdateSessions{
							Sessions: im.ProtoSessions,
						},
					},
				})
			case *IClose:
				log.Info("proctor got IClose message, now closing.", "im", im)
				cancel()
			}

		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
