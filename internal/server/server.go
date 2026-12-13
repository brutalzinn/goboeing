// Package server implements the goboeing.v1.Synthesizer gRPC service.
package server

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/brutalzinn/goboeing/gen/goboeing/v1"
	"github.com/brutalzinn/goboeing/internal/audio"
	"github.com/brutalzinn/goboeing/internal/dsp"
	"github.com/brutalzinn/goboeing/internal/tts"
)

type Server struct {
	pb.UnimplementedSynthesizerServer

	mu     sync.RWMutex
	engine tts.Engine
	cache  *tts.Cache
	health *pb.HealthResponse
}

func New() *Server {
	return &Server{health: &pb.HealthResponse{State: pb.HealthResponse_STATE_LOADING, Message: "loading voice model"}}
}

// Load loads the model (slow: several seconds) and then warms the cache with
// the given phrases so the first real alerts play instantly.
func (s *Server) Load(modelsDir, cacheDir string, warm []string) {
	t0 := time.Now()
	cfg, err := tts.LoadConfig(modelsDir)
	var e tts.Engine
	if err == nil {
		e, err = tts.New(cfg)
	}
	if err != nil {
		log.Printf("engine: %v", err)
		s.setHealth(&pb.HealthResponse{State: pb.HealthResponse_STATE_ERROR, Message: err.Error()})
		return
	}
	cache := tts.NewCache(cacheDir, cfg)
	ms := time.Since(t0).Milliseconds()
	s.mu.Lock()
	s.engine, s.cache = e, cache
	s.health = &pb.HealthResponse{State: pb.HealthResponse_STATE_READY, Engine: e.Name(), Message: "ready", LoadMs: ms}
	s.mu.Unlock()
	log.Printf("engine %s ready in %d ms", e.Name(), ms)

	for _, t := range warm {
		if _, ok := cache.Get(t, 1); ok {
			continue
		}
		if c, err := e.Synthesize(t, 1); err == nil {
			cache.Put(t, 1, c)
		} else {
			log.Printf("warm %q: %v", t, err)
		}
	}
	if len(warm) > 0 {
		log.Printf("warmed %d phrases", len(warm))
	}
}

func (s *Server) setHealth(h *pb.HealthResponse) {
	s.mu.Lock()
	s.health = h
	s.mu.Unlock()
}

func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.engine != nil {
		s.engine.Close()
		s.engine = nil
	}
}

func (s *Server) Health(context.Context, *pb.HealthRequest) (*pb.HealthResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.health, nil
}

func (s *Server) Synthesize(ctx context.Context, r *pb.SynthesizeRequest) (*pb.SynthesizeResponse, error) {
	text := strings.TrimSpace(r.GetText())
	if text == "" {
		return nil, status.Error(codes.InvalidArgument, "text is empty")
	}
	speed := r.GetSpeed()
	if speed <= 0 {
		speed = 1
	}
	s.mu.RLock()
	e, cache, h := s.engine, s.cache, s.health
	s.mu.RUnlock()
	if e == nil {
		return nil, status.Errorf(codes.Unavailable, "voice engine not ready: %s", h.GetMessage())
	}

	t0 := time.Now()
	clip, cached := cache.Get(text, speed)
	if !cached {
		var err error
		if clip, err = e.Synthesize(text, speed); err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		cache.Put(text, speed, clip)
	}
	if r.GetEffect() == pb.Effect_EFFECT_COCKPIT {
		o := dsp.DefaultOptions()
		if r.GetDrive() > 0 {
			o.Drive = float64(r.GetDrive())
		}
		clip = &audio.Clip{Samples: dsp.CockpitSpeaker(clip.Samples, clip.SampleRate, o), SampleRate: clip.SampleRate}
	}
	clip = repeat(clip, int(r.GetRepeat()), int(r.GetGapMs()))
	return &pb.SynthesizeResponse{
		Wav:        audio.EncodeWAV(clip),
		SampleRate: int32(clip.SampleRate),
		DurationMs: int32(clip.DurationMs()),
		LatencyMs:  time.Since(t0).Milliseconds(),
		Cached:     cached,
		Engine:     e.Name(),
	}, nil
}

func repeat(c *audio.Clip, n, gapMs int) *audio.Clip {
	if n <= 1 {
		return c
	}
	gap := make([]float32, c.SampleRate*gapMs/1000)
	out := make([]float32, 0, n*(len(c.Samples)+len(gap)))
	for i := 0; i < n; i++ {
		if i > 0 {
			out = append(out, gap...)
		}
		out = append(out, c.Samples...)
	}
	return &audio.Clip{Samples: out, SampleRate: c.SampleRate}
}
