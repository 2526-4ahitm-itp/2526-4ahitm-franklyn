package handlers

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	"github.com/coder/websocket"
	"github.com/google/uuid"
)

type Hub struct {
	clients map[uuid.UUID]*BaseClient

	// map of examId -> sessionId -> Sentinel
	examSentinels map[uuid.UUID]map[uuid.UUID]*SentinelClient

	// map of examId -> []Proctor
	examProctors map[uuid.UUID][]*ProctorClient

	register   chan *regReq
	unregister chan WebsocketClient

	system chan ClientMessage

	stop    chan struct{}
	didStop chan struct{}

	waitGroupMutex sync.Mutex
	waitGroup      sync.WaitGroup
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[uuid.UUID]*BaseClient),

		examSentinels: make(map[uuid.UUID]map[uuid.UUID]*SentinelClient),

		examProctors: make(map[uuid.UUID][]*ProctorClient),

		register:   make(chan *regReq),
		unregister: make(chan WebsocketClient),
		system:     make(chan ClientMessage),

		stop:    make(chan struct{}),
		didStop: make(chan struct{}),

		waitGroup: sync.WaitGroup{},
	}
}

func (h *Hub) Shutdown(ctx context.Context) error {
	close(h.stop)
	select {
	case <-h.didStop:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

func (h *Hub) Register(client WebsocketClient) error {
	errc := make(chan error, 1)
	req := &regReq{
		client,
		errc,
	}
	select {
	case <-h.stop:
		return wsError{
			code:    int(websocket.StatusGoingAway),
			message: "server shuting down",
		}
	case h.register <- req:
		return <-errc
	}
}

func (h *Hub) Unregister(client WebsocketClient) {
	select {
	case h.unregister <- client:
	case <-h.stop:
	}
}

type BaseClient struct {
	// a unique server side session id that is used to identify issues with a
	// specific connection so reconnects do not count as the same connection etc.
	// IMPORTANT: THIS IS INTERNAL ONLY AND NEVER EXPOSED TO CLIENTS.
	// Proctors still stubscribe session ids and not connection ids
	connectionId *uuid.UUID

	exam *db.FrExam
	user *db.FrUser
}

type ClientMessage interface {
	isMsg()
}

// Subscribtion message a Proctor sends to the hub to get subscribe to a certain
// session id.
// The Proctor will get updates/frames etc. about this sessionId
// The connectionid is the Proctors internal connectionid.
type ProctorSubSentinelMsg struct {
	ProctorConnectionid *uuid.UUID
	SessionId           *uuid.UUID
}

func (s *ProctorSubSentinelMsg) isMsg() {}

type WebsocketClient interface {
	GetBaseClient() *BaseClient
	SetBaseClient(*BaseClient)
}

type SentinelClient struct {
	baseClient *BaseClient
	sessionId  *uuid.UUID
}

func (c *SentinelClient) GetBaseClient() *BaseClient {
	return c.baseClient
}

func (c *SentinelClient) SetBaseClient(bc *BaseClient) {
	c.baseClient = bc
}

type ProctorClient struct {
	baseClient *BaseClient
}

func (c *ProctorClient) GetBaseClient() *BaseClient {
	return c.baseClient
}

func (c *ProctorClient) SetBaseClient(bc *BaseClient) {
	c.baseClient = bc
}

type regReq struct {
	client WebsocketClient
	errc   chan error
}

type wsError struct {
	code    int
	message string
}

var (
	MkErrSentinelSessionAlreadyHasASentinel = func(
		sessId *uuid.UUID,
		existing *uuid.UUID,
		other *uuid.UUID,
	) *wsError {
		return &wsError{
			code: 4409,
			message: fmt.Sprintf(
				"a sentinel session (%s) already exists with a sentinel (%s)."+
					"new sentinel (%s) is rejected because of conflict.",
				sessId.String(), existing.String(), other.String(),
			),
		}
	}
)

func (e wsError) Error() string {
	return fmt.Sprintf("[%d] %s", e.code, e.message)
}

// WebSocket hub doing all the arrangements and modifications of the hub.
// Checks and modifications based on those checks must only happen here to
// circumvent time-of-check to time-of-use [DEF](https://cwe.mitre.org/data/definitions/367.html)
// This thing is naively overingineered but will hopefully get better in the future
func (h *Hub) StartWebsocketHub(log *slog.Logger) error {
MAIN:
	for {
		select {
		case regReq := <-h.register:
			switch c := regReq.client.(type) {
			case *ProctorClient:
				log.Info("=== NEW PROCTOR")

				pArr := h.examProctors[c.baseClient.exam.ID]

				pArr = append(pArr, c)

				h.clients[*c.baseClient.connectionId] = c.baseClient
				h.examProctors[c.baseClient.exam.ID] = pArr

				regReq.errc <- nil

			case *SentinelClient:
				log.Info("=== NEW SENTINEL")

				inner, ok := h.examSentinels[c.GetBaseClient().exam.ID]
				if !ok {
					inner = make(map[uuid.UUID]*SentinelClient)
					h.examSentinels[c.baseClient.exam.ID] = inner
				} else if existing, ok := inner[*c.sessionId]; ok {
					regReq.errc <- *MkErrSentinelSessionAlreadyHasASentinel(
						existing.sessionId,
						existing.baseClient.connectionId,
						c.baseClient.connectionId,
					)
					continue MAIN
				}

				inner[*c.sessionId] = c
				h.clients[*c.baseClient.connectionId] = c.baseClient

				regReq.errc <- nil
			}

		case unregReq := <-h.unregister:
			switch c := unregReq.(type) {
			case *ProctorClient:
				log.Info("=== UNREGISTER PROCTOR")

				proctors, ok := h.examProctors[c.baseClient.exam.ID]
				newProctors := []*ProctorClient{}

				if !ok {
					log.Warn("invalid state 70984231: proctors array is empty before unregister")
				} else {
					for _, p := range proctors {
						if *p.baseClient.connectionId != *c.baseClient.connectionId {
							newProctors = append(newProctors, p)
						}
					}
				}

				if len(newProctors) == 0 {
					delete(h.examProctors, c.baseClient.exam.ID)
				} else {
					h.examProctors[c.baseClient.exam.ID] = newProctors
				}
				delete(h.clients, *c.baseClient.connectionId)

			case *SentinelClient:
				log.Info("=== UNREGISTER SENTINEL")

				delete(h.examSentinels[c.baseClient.exam.ID], *c.sessionId)

				if len(h.examSentinels[c.baseClient.exam.ID]) == 0 {
					delete(h.examSentinels, c.baseClient.exam.ID)
				}
				delete(h.clients, *c.baseClient.connectionId)
			}

		case msg := <-h.system:
			switch msg.(type) {
			case *ProctorSubSentinelMsg:
				log.Info("a proctor has subbed", "msg", msg)
			}

		case <-h.stop:
			log.Info("websocket hub shutting down! Waiting for tasks to stop...")
			h.waitGroupMutex.Lock()
			h.waitGroup.Wait()
			close(h.didStop)
			h.waitGroupMutex.Unlock()
			log.Info("All tasks stopped, websocket hub stopped")
			return nil
		}
	}
}
