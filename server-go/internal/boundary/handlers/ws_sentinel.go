package handlers

import (
	"context"
	"log/slog"
	"time"

	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SentinelClient struct {
	BaseClient
	sessionId *uuid.UUID

	ch chan ISentinelMsg
}

func ConstructSentinelClient(
	ctx context.Context,
	pool *pgxpool.Pool,
	user *db.FrUser,
	exam *db.FrExam,
) (*SentinelClient, *wsv1.ServerToSentinel, error) {

	if exam.State == db.FrExamStateTypeEnded ||
		exam.State == db.FrExamStateTypeScheduled {
		return nil, nil, MkErrExamStateMismatch(exam.State)
	}

	examSession, err := db.InTxV(ctx, pool, func(q *db.Queries) (*db.FrExamSession, error) {
		return q.UpsertExamSession(ctx, db.UpsertExamSessionParams{
			StudentID: user.ID,
			ExamID:    exam.ID,
			JoinedAt:  time.Now(),
		})
	})

	if err != nil {
		return nil, nil, MkErrInternal(890435)
	}

	client := &SentinelClient{
		sessionId: &examSession.ID,
		ch:        make(chan ISentinelMsg),
	}

	answer := &wsv1.ServerToSentinel{}

	answer.SetRegisterApproveSentinel(&wsv1.RegisterApproveSentinel{
		Session: mapDbExamSessionToProtoExam(examSession),
	})

	return client, answer, nil

}

func HandleSentinelClient(
	ctx context.Context,
	log *slog.Logger,
	client *SentinelClient,
	hub *hub,
	pool *pgxpool.Pool,
	pIO *ProtoIO[
		*wsv1.SentinelToServer,
		*wsv1.ServerToSentinel,
	],
	msgs <-chan *wsv1.SentinelToServer,
) error {
	log = log.WithGroup("sentinel")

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

			log.Info("sentinel message", "msg", msg)

			switch m := msg.PayloadOneof.(type) {
			case *wsv1.SentinelToServer_Thumbnail:
				Hub.lock.RLock()
				for _, e := range Hub.subs[*client.sessionId] {
					go func() {
						select {
						case e.ch <- &ThumbnailMsg{
							fromSession: client.sessionId,
							frameMsg:    m.Thumbnail,
						}:
						case <-ctx.Done():
						}
					}()
				}
				Hub.lock.RUnlock()
			}

		case imsg := <-client.ch:
			log.Info("internal message to sentinel", "imsg", imsg)

		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
