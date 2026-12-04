package handlers

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/config"
	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/proto/franklyn/ws/v1"
	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// type Hub struct {
// 	clients    map[uuid.UUID]*Client
// 	register   chan *Client
// 	unregister chan *Client
// }
//
// type Client struct {
// 	// a unique server side session id that is used to identify issues with a
// 	// specific connection so reconnects do not count as the same connection
// 	connectionId uuid.UUID
//
// 	examId    uuid.UUID
// 	studentId uuid.UUID
//
// 	// the id in the database
// 	sessionId uuid.UUID
// 	conn      *websocket.Conn
// }

// var h = &Hub{
// 	clients:    make(map[uuid.UUID]*Client),
// 	register:   make(chan *Client),
// 	unregister: make(chan *Client),
// }

func HandleWebsocket(cfg *config.Config, log *slog.Logger, pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)

		if err != nil {
			http.Error(w, "failed to connect websocket", 400)
		}

		connectionId, err := uuid.NewV7()
		if err != nil {
			log.Error("failed to create a uuidv7 for connection", "error", err)
			_ = c.Close(websocket.StatusInternalError, "internal")
			return
		}

		defer func() {
			if err = c.CloseNow(); err != nil {
				log.Error("failed to close now", "connectionId", connectionId)
			}
		}()

		log.Info(fmt.Sprintf("new sentinel connection as %s", connectionId.String()))

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		go func() {
			if err = Pinger(ctx, c); err != nil {
				log.Warn("pinger failed",
					"connectionId", connectionId,
					"error", err)
				_ = c.CloseNow()
				cancel()
			}
		}()

		pIO := NewProtoIO(ctx, c)

		// TODO: auth here

		// client = &Client{
		// 	conn:         c,
		// 	connectionId: connectionId,
		// 	sessionId:    connectionId, // TODO: change this to a db id
		// 	examId:       connectionId, // TODO: change this to a db id
		// 	studentId:    connectionId, // TODO: change this to a db id
		// }
		//
		// h.register <- client

		for {
			pMsg, err := pIO.ReadMessage[*wsv1.ProctorToServer](ctx)
			log.Debug("received: ", "msg", pMsg)
			if err != nil {
				log.Debug("message parse error", "error", err)
				_ = pIO.WriteMessage(ctx, &wsv1.ServerToSentinel{
					PayloadOneof: &wsv1.ServerToSentinel_Error{
						Error: &wsv1.Error{
							Code:    123,
							Message: "bad message",
						},
					},
				})
				break
			}
		}

		if err = c.Close(websocket.StatusNormalClosure, "bye"); err != nil {
			log.Warn("failed to close with a normal closure",
				"connectionId", connectionId,
				"error", err)
		}
	}
}

func Pinger(ctx context.Context, c *websocket.Conn) error {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := c.Ping(pctx)
			cancel()
			if err != nil {
				return err
			}
		}
	}
}
