package handlers

import (
	"github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/internal/db"
	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
	"github.com/google/uuid"
)

type BaseClient struct {
	// a unique server side session id that is used to identify issues with a
	// specific connection so reconnects do not count as the same connection etc.
	// IMPORTANT: THIS IS INTERNAL ONLY AND NEVER EXPOSED TO CLIENTS.
	// Proctors still stubscribe session ids and not connection ids
	connectionId *uuid.UUID

	exam *db.FrExam
	user *db.FrUser

	Done chan struct{}
}

type WebsocketClient interface {
	GetBaseClient() *BaseClient
	SetBaseClient(*BaseClient)
}

func (c *BaseClient) GetBaseClient() *BaseClient {
	return c
}

func (c *BaseClient) SetBaseClient(oc *BaseClient) {
	*c = *oc
}

// === Code Message

type ISentinelMsg interface {
	isISentinelMsg()
}

// === Proctor Messages

type IProctorMsg interface {
	isIProctorMsg()
}

type ThumbnailMsg struct {
	FromSession *uuid.UUID
	FrameMsg    *wsv1.Thumbnail
}

func (m *ThumbnailMsg) isIProctorMsg() {}

type UpdateSessionsMsg struct {
	ProtoSessions []*wsv1.Session
}

func (m *UpdateSessionsMsg) isIProctorMsg() {}

// === All messages

type IClose struct {
	Code   int
	Reason string
}

func (m *IClose) isIProctorMsg()  {}
func (m *IClose) isISentinelMsg() {}
