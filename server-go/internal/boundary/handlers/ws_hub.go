package handlers

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
)

type hub struct {
	lock sync.RWMutex

	waitGroup      sync.WaitGroup
	waitGroupMutex sync.Mutex

	clients map[uuid.UUID]*BaseClient

	// map of examId -> sessionId -> Sentinel
	examSentinels map[uuid.UUID]map[uuid.UUID]*SentinelClient

	// map of examId -> []Proctor
	examProctors map[uuid.UUID][]*ProctorClient

	// map of procotor connId -> sentinel sessionId
	subscriptions map[uuid.UUID][]uuid.UUID
}

var Hub = &hub{
	lock: sync.RWMutex{},

	waitGroup:      sync.WaitGroup{},
	waitGroupMutex: sync.Mutex{},

	clients:       make(map[uuid.UUID]*BaseClient),
	examSentinels: make(map[uuid.UUID]map[uuid.UUID]*SentinelClient),
	examProctors:  make(map[uuid.UUID][]*ProctorClient),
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

func (h *hub) Register(client WebsocketClient) error {
	h.lock.Lock()
	defer h.lock.Unlock()

	switch c := client.(type) {
	case *ProctorClient:
		pArr := h.examProctors[c.exam.ID]

		pArr = append(pArr, c)

		h.clients[*c.connectionId] = &c.BaseClient
		h.examProctors[c.exam.ID] = pArr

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
		proctors, ok := h.examProctors[c.exam.ID]
		newProctors := []*ProctorClient{}

		if !ok {
			return MkErrInternal(9782345)
		} else {
			for _, p := range proctors {
				if *p.connectionId != *c.connectionId {
					newProctors = append(newProctors, p)
				}
			}
		}

		if len(newProctors) == 0 {
			delete(h.examProctors, c.exam.ID)
		} else {
			h.examProctors[c.exam.ID] = newProctors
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
