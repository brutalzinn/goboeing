// Command goboeing runs the voice-synthesizer plugin as a gRPC server.
package main

import (
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"google.golang.org/grpc"

	pb "github.com/brutalzinn/goboeing/gen/goboeing/v1"
	"github.com/brutalzinn/goboeing/internal/server"
)

func main() {
	addr := flag.String("addr", env("GOBOEING_ADDR", "127.0.0.1:50051"), "gRPC listen address")
	models := flag.String("models", env("GOBOEING_MODELS", "models"), "models folder (with config.json)")
	cache := flag.String("cache", env("GOBOEING_CACHE", defaultCache()), "clip cache folder ('' = memory only)")
	warm := flag.String("warm", os.Getenv("GOBOEING_WARM"), "phrases to pre-generate at startup, separated by '|'")
	flag.Parse()

	lis, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	srv := server.New()
	g := grpc.NewServer()
	pb.RegisterSynthesizerServer(g, srv)

	go srv.Load(*models, *cache, split(*warm))

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		g.GracefulStop()
	}()
	log.Printf("goboeing listening on %s", lis.Addr())
	if err := g.Serve(lis); err != nil {
		log.Fatal(err)
	}
	srv.Close()
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func defaultCache() string {
	d, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "goboeing", "alerts")
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, "|") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
