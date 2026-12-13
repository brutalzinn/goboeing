// Command goboeing-say asks a running goboeing server to speak text and writes the WAV.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/brutalzinn/goboeing/client"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:50051", "goboeing server")
	out := flag.String("o", "out.wav", "output WAV file")
	cockpit := flag.Bool("cockpit", true, "apply cockpit speaker effect")
	speed := flag.Float64("speed", 1, "speech speed")
	flag.Parse()
	text := strings.Join(flag.Args(), " ")

	c, err := client.Dial(*addr)
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if text == "" {
		h, err := c.Health(ctx)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s %s %s (load %d ms)\n", h.GetState(), h.GetEngine(), h.GetMessage(), h.GetLoadMs())
		return
	}
	eff := client.EffectNone
	if *cockpit {
		eff = client.EffectCockpit
	}
	r, err := c.Synthesize(ctx, &client.Request{Text: text, Speed: float32(*speed), Effect: eff})
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, r.GetWav(), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s: %d ms audio, %d ms latency, cached=%v, %s\n", *out, r.GetDurationMs(), r.GetLatencyMs(), r.GetCached(), r.GetEngine())
}
