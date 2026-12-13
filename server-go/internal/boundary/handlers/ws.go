package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"time"

	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/service"
	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
)

type RegisterGate func(context.Context, *db.FrUser) bool

type WsHandler[R ProtoToServerMessage, W ProtoMessage] func(
	context.Context,
	*slog.Logger,
	WebsocketClient,
	*Hub,
	*ProtoIO[R, W],
	R,
) error

type WebsocketServer struct {
	gctx context.Context
	cfg  *config.Config
	pool *pgxpool.Pool
	hub  *Hub
	oidc *service.OIDC
	log  *slog.Logger
}

func NewWebsocketServer(
	ctx context.Context,
	cfg *config.Config,
	pool *pgxpool.Pool,
	hub *Hub,
	oidc *service.OIDC,
	log *slog.Logger,
) WebsocketServer {
	return WebsocketServer{
		ctx, cfg, pool, hub, oidc, log,
	}
}

func (s *WebsocketServer) HandleWebsocket[R ProtoToServerMessage, W ProtoToClientMessage](
	handle WsHandler[R, W],
	gate RegisterGate,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.hub.waitGroupMutex.Lock()
		s.hub.waitGroup.Add(1)
		s.hub.waitGroupMutex.Unlock()
		defer s.hub.waitGroup.Done()

		c, err := websocket.Accept(w, r, nil)

		if err != nil {
			http.Error(w, "failed to connect websocket", 400)
			return
		}

		connectionId, err := uuid.NewV7()
		if err != nil {
			s.log.Error("failed to create a uuidv7 for connection", "error", err)
			_ = c.Close(websocket.StatusInternalError, "internal")
			return
		}

		log := s.log.With("conn_id", connectionId)

		log.Info("new connection with message types",
			"R", fmt.Sprintf("%T", *new(R)),
			"W", fmt.Sprintf("%T", *new(W)),
		)

		ctx, cancel := context.WithCancel(s.gctx)
		defer cancel()

		go func() {
			if err := Pinger(ctx, c); err != nil {
				log.Warn("pinger failed",
					"error", err)
				_ = c.Close(websocket.StatusGoingAway, "liveness probe failed")
				cancel()
			}
		}()

		var client WebsocketClient

		pIO := NewProtoIO[R, W](c, log)

		msgs := pIO.Chan(ctx)

		select {
		case msg, ok := <-msgs:
			if !ok {
				_ = c.Close(4400, "bad request")
				return
			}

			client, err = s.RegisterClient(
				ctx, log, &pIO, &connectionId, gate, msg,
			)

			if err != nil {
				if err, ok := errors.AsType[wsError](err); ok {
					_ = c.Close(websocket.StatusCode(err.code), err.message)
				} else {
					_ = c.Close(4400, "uh 70298354")
				}
				return
			}

			defer func(ctx context.Context) {
				// cleanup
				s.hub.Unregister(client)
				switch client.(type) {
				case *SentinelClient:
					noCancelCtx := context.WithoutCancel(ctx)
					_, err := db.InTxV(noCancelCtx, s.pool, func(q *db.Queries) (*db.FrExamSession, error) {
						return q.UpsertExamSession(noCancelCtx, db.UpsertExamSessionParams{
							StudentID: client.GetBaseClient().user.ID,
							ExamID:    client.GetBaseClient().exam.ID,
						})
					})
					if err != nil {
						log.Warn("failed to update exam session on sentinel disconnect", "error", err)
					}
				}
			}(ctx)
		case <-ctx.Done():
		}

		var handleErr error

		var rcvMsg R
		rcvMsg = rcvMsg.ProtoReflect().New().Interface().(R)
		var wrtMsg W
		wrtMsg = wrtMsg.ProtoReflect().New().Interface().(W)

		for {
			select {
			case msg, ok := <-msgs:
				if !ok {
					return
				}
				log.Info("message received", "msg", msg)

				err := handle(ctx, log.WithGroup("handle"), client, s.hub, &pIO, msg)
				if err != nil {
					log.Error("handle error")
				}
			case <-ctx.Done():
				if s.gctx.Err() != nil {
					_ = c.Close(websocket.StatusGoingAway, "server shutting down")
				} else {
					_ = c.Close(websocket.StatusNormalClosure, "bye")
				}
				return
			}
		}
	}
}

var (
	ErrFirstMessageMustBeRegister wsError = wsError{
		code:    int(websocket.StatusPolicyViolation),
		message: "first message must be a register message",
	}

	ErrUnauthenticated wsError = wsError{
		code:    4401,
		message: "unauthenticated",
	}
	ErrUnauthorized wsError = wsError{
		code:    4403,
		message: "unauthorized",
	}

	ErrExamNotFound wsError = wsError{
		code:    4404,
		message: "exam not found",
	}

	MkErrInternal = func(code int) wsError {
		return wsError{
			code:    4500,
			message: fmt.Sprintf("internal server error (%d)", code),
		}
	}

	MkErrExamStateMismatch = func(state db.FrExamStateType) wsError {
		return wsError{
			code: 4409,
			message: fmt.Sprintf(
				"exam is `%s`, must be `%s` or `%s`",
				state,
				db.FrExamStateTypeOpen,
				db.FrExamStateTypeLive,
			),
		}
	}
)

// ctx, log, pIO, connID, gate, msg,
func (s *WebsocketServer) RegisterClient[R ProtoToServerMessage, W ProtoToClientMessage](
	ctx context.Context,
	log *slog.Logger,
	pIO *ProtoIO[R, W],
	connectionId *uuid.UUID,
	gate RegisterGate,
	msg R,
) (WebsocketClient, error) {
	reg := msg.GetRegister()

	if reg == nil {
		return nil, ErrFirstMessageMustBeRegister
	}

	pin := reg.GetPin()
	jwt := reg.GetJwt()

	ret, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*struct {
		*gooidc.IDToken
		*db.FrUser
	}, error) {
		idToken, err := s.oidc.TokenVerifier.Verify(ctx, jwt)
		if err != nil {
			return nil, err
		}

		user, err := service.PersistedUser(ctx, q, idToken, s.cfg)
		if err != nil {
			return nil, err
		}

		return &struct {
			*gooidc.IDToken
			*db.FrUser
		}{
			idToken,
			user,
		}, nil
	})

	if err != nil {
		return nil, ErrUnauthenticated
	}

	gateOk := gate(ctx, ret.FrUser)

	if !gateOk {
		return nil, ErrUnauthorized
	}

	actx := middleware.CtxWithJwtUser(ctx, ret.IDToken)

	exam, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrExam, error) {
		return q.FindExamByPin(ctx, int16(pin))
	})

	if err != nil {
		return nil, ErrExamNotFound
	}

	var client WebsocketClient

	var answer W
	answer = answer.ProtoReflect().New().Interface().(W)

	switch a := any(answer).(type) {
	case *wsv1.ServerToSentinel:

		if exam.State == db.FrExamStateTypeEnded ||
			exam.State == db.FrExamStateTypeScheduled {
			return nil, MkErrExamStateMismatch(exam.State)
		}

		examSession, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrExamSession, error) {
			return q.UpsertExamSession(ctx, db.UpsertExamSessionParams{
				StudentID: ret.ID,
				ExamID:    exam.ID,
				JoinedAt:  time.Now(),
			})
		})

		if err != nil {
			return nil, MkErrInternal(890435)
		}

		client = &SentinelClient{
			sessionId: &examSession.ID,
		}

		a.SetRegisterApproveSentinel(&wsv1.RegisterApproveSentinel{
			Session: mapDbExamSessionToProtoExam(examSession),
		})
	case *wsv1.ServerToProctor:
		if err := middleware.RequireRole(actx, []string{"franklyn-admin"}); exam.TeacherID.ID() != ret.ID.ID() && err != nil {
			return nil, ErrUnauthorized
		}

		client = &ProctorClient{}

		a.SetRegisterApproveProctor(&wsv1.RegisterApproveProctor{
			Exam: mapDbExamToProtoExam(exam),
		})
	default:
		panic(fmt.Sprintf("unhandled client message type %T", answer))
	}

	baseClient := &BaseClient{
		connectionId: connectionId,

		user: ret.FrUser,
		exam: exam,
	}

	client.SetBaseClient(baseClient)

	err = s.hub.Register(client)

	if err != nil {
		return nil, err
	}

	log.Info(
		"successfully register with",
		"pin", pin,
	)

	_ = pIO.WriteMessage(ctx, answer)

	return client, nil
}

func Pinger(ctx context.Context, c *websocket.Conn) error {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := c.Ping(pctx)
			cancel()
			if ctx.Err() != nil {
				return nil
			} else if err != nil {
				return err
			}
		}
	}
}
