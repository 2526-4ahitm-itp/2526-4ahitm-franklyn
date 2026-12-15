package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/boundary/middleware"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/service"
	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coreos/go-oidc/v3/oidc"
)

type RegisterGate func(context.Context, *db.FrUser) bool

type WsHandler[R ProtoToServerMessage, W ProtoMessage, C WebsocketClient] func(
	context.Context,
	context.CancelFunc,
	*slog.Logger,
	C,
	*hub,
	*pgxpool.Pool,
	*ProtoIO[R, W],
	<-chan R,
) error

type ClientConstructor[C WebsocketClient, W ProtoToClientMessage] func(context.Context, *pgxpool.Pool, *db.FrUser, *db.FrExam) (C, W, error)

type WebsocketServer struct {
	gctx context.Context
	cfg  *config.Config
	pool *pgxpool.Pool
	oidc *service.OIDC
	log  *slog.Logger
}

func NewWebsocketServer(
	ctx context.Context,
	cfg *config.Config,
	pool *pgxpool.Pool,
	oidc *service.OIDC,
	log *slog.Logger,
) WebsocketServer {
	return WebsocketServer{
		ctx, cfg, pool, oidc, log,
	}
}

func (s *WebsocketServer) HandleWebsocket[R ProtoToServerMessage, W ProtoToClientMessage, C WebsocketClient](
	handle WsHandler[R, W, C],
	gate RegisterGate,
	constructor ClientConstructor[C, W],
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		Hub.waitGroupMutex.Lock()
		Hub.waitGroup.Add(1)
		Hub.waitGroupMutex.Unlock()
		defer Hub.waitGroup.Done()

		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			InsecureSkipVerify: true,
		})

		if err != nil {
			http.Error(w, "failed to connect websocket", 400)
			return
		}

		// sets the message limit to 8MiB
		c.SetReadLimit(8 << 20)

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

		var client C

		pIO := NewProtoIO[R, W](c, log)

		msgs := pIO.Chan(ctx)

		select {
		case msg, ok := <-msgs:
			if !ok {
				_ = c.Close(4400, "bad request")
				return
			}

			client, err = s.RegisterClient(
				ctx, log, &pIO, &connectionId, gate, msg, constructor,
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
				cleanupCtx, cancel := context.WithTimeout(context.Background(), time.Second*10)
				time.AfterFunc(10*time.Second, cancel)

				_ = Hub.Unregister(client)
				close(client.GetBaseClient().Done)
				CollectAndBroadcastSentinelSessions(cleanupCtx, client.GetBaseClient().exam.ID)

				switch any(client).(type) {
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
			// we fall through so we get correct cosmetic shutdown messages
			// without duplicating for free.
			// Fallthrough here means we instantly match the next <-ctx.Done()
			// and get its messages for free.
			// TODO: This is still scuffed and a better solution should be used
		}

		handleErr := make(chan error, 1)
		if client.GetBaseClient() != nil {
			go func() {
				handleErr <- handle(ctx, cancel, log, client, Hub, s.pool, &pIO, msgs)
			}()
		} else {
			close(handleErr)
		}

		select {
		case err := <-handleErr:
			if err == nil {
				log.Info("websocket conn says bye")
				_ = c.Close(websocket.StatusNormalClosure, "bye")
			} else {
				log.Error("websocket handler failed", "error", err)
				_ = c.Close(4500, "internal server error")
			}
		case <-ctx.Done():
			if s.gctx.Err() != nil {
				_ = c.Close(websocket.StatusGoingAway, "server shutting down")
			} else {
				_ = c.Close(websocket.StatusNormalClosure, "bye")
			}
			err = <-handleErr
			log.Error("handler error", "error", err)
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
func (s *WebsocketServer) RegisterClient[R ProtoToServerMessage, W ProtoToClientMessage, C WebsocketClient](
	ctx context.Context,
	log *slog.Logger,
	pIO *ProtoIO[R, W],
	connectionId *uuid.UUID,
	gate RegisterGate,
	msg R,
	constructor ClientConstructor[C, W],
) (C, error) {
	reg := msg.GetRegister()
	var zero C

	if reg == nil {
		return zero, ErrFirstMessageMustBeRegister
	}

	pin := reg.GetPin()
	jwt := reg.GetJwt()

	var idToken *oidc.IDToken
	var user *db.FrUser

	err := db.InTx(ctx, s.pool, func(q *db.Queries) error {
		token, err := s.oidc.TokenVerifier.Verify(ctx, jwt)
		if err != nil {
			return err
		}

		fu, err := service.PersistedUser(ctx, q, token, s.cfg)
		if err != nil {
			return err
		}

		idToken = token
		user = fu
		return nil
	})

	if err != nil {
		return zero, ErrUnauthenticated
	}

	gateOk := gate(ctx, user)

	if !gateOk {
		return zero, ErrUnauthorized
	}

	authCtx := middleware.CtxWithJwtUser(ctx, idToken)

	exam, err := db.InTxV(ctx, s.pool, func(q *db.Queries) (*db.FrExam, error) {
		return q.FindExamByPin(ctx, int16(pin))
	})

	if err != nil {
		return zero, ErrExamNotFound
	}

	client, answer, err := constructor(authCtx, s.pool, user, exam)

	if err != nil {
		return zero, err
	}

	baseClient := &BaseClient{
		connectionId: connectionId,

		user: user,
		exam: exam,

		Done: make(chan struct{}),
	}

	client.SetBaseClient(baseClient)

	err = Hub.Register(ctx, client)

	if err != nil {
		return zero, err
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
