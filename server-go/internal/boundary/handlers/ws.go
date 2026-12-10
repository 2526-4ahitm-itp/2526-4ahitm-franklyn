package handlers

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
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

type Hub struct {
	clients map[uuid.UUID]*Client

	// map of examId -> sessionId -> Sentinel
	// examSentinels map[uuid.UUID]map[uuid.UUID]*Client

	register   chan *Client
	unregister chan *Client
}

type Client struct {
	// a unique server side session id that is used to identify issues with a
	// specific connection so reconnects do not count as the same connection etc.
	// IMPORTANT: THIS IS INTERNAL ONLY AND NEVER EXPOSED TO CLIENTS.
	// Proctors still stubscribe session ids and not connection ids
	connectionId *uuid.UUID
	//
	// examId *db.FrExam
	// user   *db.FrUser
	//
	// conn *websocket.Conn
}

var h = &Hub{
	clients: make(map[uuid.UUID]*Client),

	register:   make(chan *Client),
	unregister: make(chan *Client),
}

func StartWebsocketHub(ctx context.Context, wg *sync.WaitGroup, pool *pgxpool.Pool, log *slog.Logger) {
	wg.Add(1)
	for {
		select {
		case nc := <-h.register:
			h.clients[*nc.connectionId] = nc
		case oc := <-h.unregister:
			delete(h.clients, *oc.connectionId)
		case <-ctx.Done():
			log.Info("websocket hub shutting down")
			wg.Done()
			return
		}
	}
}

type RegisterGate func(context.Context, *db.FrUser) bool

type WsHandler[R ProtoToServerMessage, W ProtoMessage] func(
	context.Context,
	*slog.Logger,
	*ProtoIO[R, W],
	R,
) error

func HandleWebsocket[R ProtoToServerMessage, W ProtoToClientMessage](
	gctx context.Context,
	wg *sync.WaitGroup,
	cfg *config.Config,
	parenLog *slog.Logger,
	pool *pgxpool.Pool,
	oidc *service.OIDC,
	handle WsHandler[R, W],
	gate RegisterGate,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wg.Add(1)

		c, err := websocket.Accept(w, r, nil)

		if err != nil {
			http.Error(w, "failed to connect websocket", 400)
			return
		}

		connectionId, err := uuid.NewV7()
		if err != nil {
			parenLog.Error("failed to create a uuidv7 for connection", "error", err)
			_ = c.Close(websocket.StatusInternalError, "internal")
			return
		}

		log := parenLog.With("conn_id", connectionId)

		log.Info("new connection with message types",
			"R", fmt.Sprintf("%T", *new(R)),
			"W", fmt.Sprintf("%T", *new(W)),
		)

		ctx, cancel := context.WithCancel(gctx)

		var cleanupFunc = func() error {
			return nil
		}

		defer func() {
			if err := cleanupFunc(); err != nil {
				log.Warn("failed cleaup", "error", err)
			}
			_ = c.CloseNow()
			cancel()
			wg.Done()
		}()

		go func() {
			if err := Pinger(ctx, c); err != nil {
				log.Warn("pinger failed",
					"error", err)
				_ = c.Close(websocket.StatusGoingAway, "liveness probe failed")
				cancel()
			}
		}()

		pIO := NewProtoIO[R, W](c, log)

		msgs := pIO.Chan(ctx)

		// context with authentication attatched
		var actx context.Context

		select {
		case msg, ok := <-msgs:
			var answer W
			answer = answer.ProtoReflect().New().Interface().(W)

			close := false
			if !ok {
				close = true
			}
			reg := msg.GetRegister()

			if reg == nil {
				close = true
			}

			if close {
				_ = c.Close(websocket.StatusPolicyViolation, "first message must be a register message")
				return
			}

			// TODO: Acutally register

			pin := reg.GetPin()
			jwt := reg.GetJwt()

			ret, err := db.InTxV(ctx, pool, func(q *db.Queries) (*struct {
				*gooidc.IDToken
				*db.FrUser
			}, error) {
				idToken, err := oidc.TokenVerifier.Verify(ctx, jwt)
				if err != nil {
					return nil, err
				}

				user, err := service.PersistedUser(ctx, q, idToken, cfg)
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
				log.Warn("failed to authenticate user", "error", err)
				_ = c.Close(4401, "unauthenticated")
				return
			}

			gateOk := gate(ctx, ret.FrUser)

			if !gateOk {
				_ = c.Close(4403, "unauthorized")
				return
			}

			actx = middleware.CtxWithJwtUser(ctx, ret.IDToken)
			actx = middleware.CtxWithUser(actx, ret.FrUser)

			switch a := any(answer).(type) {
			case *wsv1.ServerToSentinel:

				exam, err := db.InTxV(ctx, pool, func(q *db.Queries) (*db.FrExam, error) {
					return q.FindExamByPin(ctx, int16(pin))
				})

				if err != nil {
					_ = c.Close(4404, "exam not found")
					return
				}

				if exam.State == db.FrExamStateTypeEnded ||
					exam.State == db.FrExamStateTypeScheduled {
					_ = c.Close(4400, fmt.Sprintf(
						"exam is `%s`, must be `%s` or `%s`",
						exam.State,
						db.FrExamStateTypeOpen,
						db.FrExamStateTypeLive,
					))
					return
				}

				examSession, err := db.InTxV(ctx, pool, func(q *db.Queries) (*db.FrExamSession, error) {
					return q.UpsertExamSession(ctx, db.UpsertExamSessionParams{
						StudentID: ret.ID,
						ExamID:    exam.ID,
						JoinedAt:  time.Now(),
					})
				})

				if err != nil {
					_ = c.Close(websocket.StatusAbnormalClosure, "sry")
					return
				}

				cleanupFunc = func() error {
					_, err := db.InTxV(ctx, pool, func(q *db.Queries) (*db.FrExamSession, error) {
						return q.UpsertExamSession(ctx, db.UpsertExamSessionParams{
							StudentID: ret.ID,
							ExamID:    exam.ID,
						})
					})
					return err
				}

				a.SetRegisterApproveSentinel(&wsv1.RegisterApproveSentinel{
					Session: mapDbExamSessionToProtoExam(examSession),
				})
			case *wsv1.ServerToProctor:

				exam, err := db.InTxV(ctx, pool, func(q *db.Queries) (*db.FrExam, error) {
					return q.FindExamByPin(ctx, int16(pin))
				})

				if err != nil {
					_ = c.Close(4404, "exam not found")
					return
				}

				a.SetRegisterApproveProctor(&wsv1.RegisterApproveProctor{
					Exam: mapDbExamToProtoExam(exam),
				})
			default:
				panic(fmt.Sprintf("unhandled client message type %T", answer))
			}

			_ = pIO.WriteMessage(ctx, answer)

			log.Info("register with", "pin", pin)
		case <-ctx.Done():
		}

		for {
			select {
			case msg, ok := <-msgs:
				if !ok {
					return
				}
				log.Info("message received", "msg", msg)

				err := handle(actx, log.WithGroup("handle"), &pIO, msg)
				if err != nil {
					log.Error("handle error")
				}
			case <-ctx.Done():
				if gctx.Err() != nil {
					_ = c.Close(websocket.StatusGoingAway, "server shutting down")
				} else {
					_ = c.Close(websocket.StatusNormalClosure, "bye")
				}
				return
			}
		}
	}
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
