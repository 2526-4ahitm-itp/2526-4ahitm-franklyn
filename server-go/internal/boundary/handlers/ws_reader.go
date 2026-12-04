package handlers

import (
	"context"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"
)

type protoError string

const (
	ErrMessageNotBinary protoError = "message is not binary"
)

func (s protoError) Error() string {
	return string(s)
}

type ProtoIO struct {
	conn *websocket.Conn
}

func NewProtoIO(ctx context.Context, conn *websocket.Conn) ProtoIO {
	return ProtoIO{conn}
}

func (pr *ProtoIO) ReadMessage[T proto.Message](ctx context.Context) (*T, error) {

	messageType, msg, err := pr.conn.Read(ctx)

	if err != nil {
		return nil, err
	}

	if messageType != websocket.MessageBinary {
		return nil, ErrMessageNotBinary
	}

	protoMessage := *new(T)

	if err := proto.Unmarshal(msg, protoMessage); err != nil {
		return nil, err
	}

	return &protoMessage, nil
}

func (pr *ProtoIO) WriteMessage(ctx context.Context, msg proto.Message) error {
	p, err := proto.Marshal(msg)

	if err != nil {
		return err
	}

	if err = pr.conn.Write(ctx, websocket.MessageBinary, p); err != nil {
		return nil
	}
	return nil
}
