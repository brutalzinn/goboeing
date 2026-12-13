// Package client is a small Go client for the goboeing synthesizer plugin.
package client

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/brutalzinn/goboeing/gen/goboeing/v1"
)

type (
	Request  = pb.SynthesizeRequest
	Response = pb.SynthesizeResponse
	Health   = pb.HealthResponse
)

const (
	EffectNone    = pb.Effect_EFFECT_UNSPECIFIED
	EffectCockpit = pb.Effect_EFFECT_COCKPIT
)

type Client struct {
	conn *grpc.ClientConn
	api  pb.SynthesizerClient
}

// Dial connects to a goboeing server, e.g. "127.0.0.1:50051".
func Dial(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, api: pb.NewSynthesizerClient(conn)}, nil
}

func (c *Client) Synthesize(ctx context.Context, r *Request) (*Response, error) {
	return c.api.Synthesize(ctx, r)
}

func (c *Client) Health(ctx context.Context) (*Health, error) {
	return c.api.Health(ctx, &pb.HealthRequest{})
}

func (c *Client) Close() error { return c.conn.Close() }
