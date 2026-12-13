package handlers

import (
	"context"
	"log/slog"

	wsv1 "github.com/2526-4ahitm-itp/2526-4ahitm-franklyn/server/proto/franklyn/ws/v1"
)

func HandleProctorClient(
	ctx context.Context,
	log *slog.Logger,
	client *ProctorClient,
	hub *Hub,
	pIO *ProtoIO[
		*wsv1.ProctorToServer,
		*wsv1.ServerToProctor,
	],
	msgs chan *wsv1.ProctorToServer,
) error {
	return nil
}
