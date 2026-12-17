package handlers

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type hub struct {
	lock sync.RWMutex

	waitGroup      sync.WaitGroup
	waitGroupMutex sync.Mutex

	// tribute to the old concurrent hashmaps

	// map of connectionId -> base client
	clients map[uuid.UUID]*BaseClient

	// map of examId -> sessionId -> sentinel
	examSentinels map[uuid.UUID]map[uuid.UUID]*SentinelClient

	// map of examId -> []Proctor
	examProctors map[uuid.UUID]map[*ProctorClient]struct{}

	// map of session id -> proc conn id -> proctor client
	subs map[uuid.UUID]map[uuid.UUID]*ProctorClient

	// reverse subs map of proctor conn id -> session ids
	subscriptions map[uuid.UUID]map[uuid.UUID]struct{}
}

var Hub = &hub{
	lock: sync.RWMutex{},

	waitGroup:      sync.WaitGroup{},
	waitGroupMutex: sync.Mutex{},

	clients:       make(map[uuid.UUID]*BaseClient),
	examSentinels: make(map[uuid.UUID]map[uuid.UUID]*SentinelClient),
	examProctors:  make(map[uuid.UUID]map[*ProctorClient]struct{}),

	subs:          make(map[uuid.UUID]map[uuid.UUID]*ProctorClient),
	subscriptions: make(map[uuid.UUID]map[uuid.UUID]struct{}),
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
	) wsError {
		return wsError{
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

func (h *hub) Wait(ctx context.Context) error {
	ch := make(chan struct{})
	go func() {
		h.waitGroupMutex.Lock()
		h.waitGroup.Wait()
		h.waitGroupMutex.Unlock()
		close(ch)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-ch:
		return nil
	}
}

func (h *hub) Register(ctx context.Context, client WebsocketClient) error {
	switch c := client.(type) {
	case *SentinelClient:
		for {
			err := h.simpleRegister(c)
			e, ok := errors.AsType[wsError](err)
			if !ok || e.code != 4409 {
				return err
			}

			h.lock.RLock()
			other := h.examSentinels[c.exam.ID][*c.sessionId]
			h.lock.RUnlock()
			if other == nil {
				continue
			}

			select {
			case other.ch <- &IClose{Code: 409, Reason: "another sentinel logged in"}:
			case <-other.Done:
			case <-ctx.Done():
				return ctx.Err()
			}

			select {
			case <-other.Done:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	case *ProctorClient:
		return h.simpleRegister(c)
	default:
		return fmt.Errorf("unknown client type %T", client)
	}
}

func (h *hub) simpleRegister(client WebsocketClient) error {
	h.lock.Lock()
	defer h.lock.Unlock()

	switch c := client.(type) {
	case *ProctorClient:
		if h.examProctors[c.exam.ID] == nil {
			h.examProctors[c.exam.ID] = make(map[*ProctorClient]struct{})
		}

		h.examProctors[c.exam.ID][c] = struct{}{}
		h.clients[*c.connectionId] = &c.BaseClient

	case *SentinelClient:
		inner, ok := h.examSentinels[c.exam.ID]

		if !ok {
			inner = make(map[uuid.UUID]*SentinelClient)
			h.examSentinels[c.exam.ID] = inner
		} else if existing, ok := inner[*c.sessionId]; ok {
			return MkErrSentinelSessionAlreadyHasASentinel(
				existing.sessionId,
				existing.connectionId,
				c.connectionId,
			)
		}

		inner[*c.sessionId] = c
		h.clients[*c.connectionId] = &c.BaseClient

	}

	return nil
}

func (h *hub) Unregister(client WebsocketClient) error {
	h.lock.Lock()
	defer h.lock.Unlock()
	switch c := client.(type) {
	case *ProctorClient:
		h.cleanupSubscriptions(c)

		delete(h.examProctors[c.exam.ID], c)
		if len(h.examProctors[c.exam.ID]) == 0 {
			delete(h.examProctors, c.exam.ID)
		}

		delete(h.clients, *c.connectionId)

	case *SentinelClient:
		delete(h.examSentinels[c.exam.ID], *c.sessionId)

		if len(h.examSentinels[c.exam.ID]) == 0 {
			delete(h.examSentinels, c.exam.ID)
		}
		delete(h.clients, *c.connectionId)
	}

	return nil
}

func (h *hub) cleanupSubscriptions(proctor *ProctorClient) {
	for sessionId := range h.subscriptions[*proctor.connectionId] {
		h.UnsubscribeSession(proctor, sessionId, false)
	}
}

func (h *hub) SubscribeSession(
	ctx context.Context,
	pool *pgxpool.Pool,
	proctor *ProctorClient,
	sessionId uuid.UUID,
) error {

	// proctors can subscribe to sessions not in the map.
	// They only have to exist in the database
	session, err := db.InTxV(ctx, pool, func(q *db.Queries) (*db.FrExamSession, error) {
		return q.FindExamSessionById(ctx, sessionId)
	})

	if err != nil {
		return err
	}

	if session.ExamID != proctor.exam.ID {
		// give back a basic 404 for unowned existing sessions.
		// ignore timing attacks
		return errors.New("exam session not found")
	}

	h.lock.Lock()
	defer h.lock.Unlock()

	if h.subs[sessionId] == nil {
		h.subs[sessionId] = make(map[uuid.UUID]*ProctorClient)
	}
	h.subs[sessionId][*proctor.connectionId] = proctor

	if h.subscriptions[*proctor.connectionId] == nil {
		h.subscriptions[*proctor.connectionId] = make(map[uuid.UUID]struct{})
	}
	h.subscriptions[*proctor.connectionId][sessionId] = struct{}{}

	return nil
}

func (h *hub) UnsubscribeSession(
	proctor *ProctorClient,
	sessionId uuid.UUID,
	lock bool,
) {
	if lock {
		h.lock.Lock()
		defer h.lock.Unlock()
	}

	delete(h.subs[sessionId], *proctor.connectionId)
	if len(h.subs[sessionId]) == 0 {
		delete(h.subs, sessionId)
	}

	delete(h.subscriptions[*proctor.connectionId], sessionId)
	if len(h.subscriptions[*proctor.connectionId]) == 0 {
		delete(h.subscriptions, *proctor.connectionId)
	}
}
