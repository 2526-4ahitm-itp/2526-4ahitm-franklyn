package handlers

import (
	"context"
	"errors"
	"log/slog"

	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"
)

type protoError string

const (
	ErrMessageNotBinary protoError = "message is not binary"
	ErrInvalidProto     protoError = "invalid protobuf message"
	ErrConnectionClosed protoError = "connection closed"
)

type ProtoToServerMessage interface {
	ProtoMessage

	GetRegister() *wsv1.Register
	SetRegister(*wsv1.Register)
}

type ProtoToClientMessage interface {
	ProtoMessage
}

type ProtoMessage interface {
	proto.Message
	GetError() *wsv1.Error
	SetError(*wsv1.Error)
}

func (s protoError) Error() string {
	return string(s)
}

type ProtoIO[R, W ProtoMessage] struct {
	conn *websocket.Conn
	log  *slog.Logger
}

func NewProtoIO[R ProtoToServerMessage, W ProtoMessage](conn *websocket.Conn, log *slog.Logger) ProtoIO[R, W] {
	return ProtoIO[R, W]{conn, log}
}

func (pr *ProtoIO[R, W]) Chan(ctx context.Context) <-chan R {
	out := make(chan R, 1)
	go func() {
		for {
			// call read with context.Background() or else it will force close
			// the connection when <-ctx.Done() without a close frame, but i
			// want a close frame.
			pMsg, err := pr.ReadMessage(context.Background())

			if errors.Is(err, ErrInvalidProto) ||
				errors.Is(err, ErrMessageNotBinary) {

				var msg W
				msg = msg.ProtoReflect().New().Interface().(W)

				msg.SetError(&wsv1.Error{
					Code:    123,
					Message: "bad message",
				})

				pr.log.Debug("websocket read", "error", err)
				_ = pr.WriteMessage(ctx, msg)
				continue
			}
			if err != nil {
				pr.log.Debug("FATAL websocket read", "error", err)
				close(out)
				return
			}

			select {
			case <-ctx.Done():
				pr.log.Debug("context is done, closing msgs channel")
				close(out)
				return
			case out <- pMsg:
				continue
			}
		}
	}()
	return out
}

func (pr *ProtoIO[R, W]) ReadMessage(ctx context.Context) (R, error) {
	var zero R

	messageType, msg, err := pr.conn.Read(ctx)

	var connClosed websocket.CloseError
	if ok := errors.As(err, &connClosed); ok {
		return zero, ErrConnectionClosed
	}

	if err != nil {
		return zero, err
	}

	if messageType != websocket.MessageBinary {
		return zero, ErrMessageNotBinary
	}

	protoMessage := zero.ProtoReflect().New().Interface().(R)

	if err := proto.Unmarshal(msg, protoMessage); err != nil {
		return zero, ErrInvalidProto
	}

	return protoMessage, nil
}

func (pr *ProtoIO[R, W]) WriteMessage(ctx context.Context, msg W) error {
	p, err := proto.Marshal(msg)

	if err != nil {
		return err
	}

	if err = pr.conn.Write(ctx, websocket.MessageBinary, p); err != nil {
		return err
	}
	return nil
}
