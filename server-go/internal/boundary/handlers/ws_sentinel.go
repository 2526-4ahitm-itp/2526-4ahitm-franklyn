package handlers

import (
	"context"
	"log/slog"

	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
)

func HandleSentinelClient(
	ctx context.Context,
	log *slog.Logger,
	client *SentinelClient,
	hub *Hub,
	pIO *ProtoIO[
		*wsv1.SentinelToServer,
		*wsv1.ServerToSentinel,
	],
	msgs <-chan *wsv1.SentinelToServer,
) error {
	return nil
}
