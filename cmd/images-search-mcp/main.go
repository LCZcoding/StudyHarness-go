package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/configenv"
	"github.com/LCZcoding/StudyHarness-go/internal/imagesmcp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	transport := flag.String("transport", "sse", "MCP transport: sse or stdio")
	addr := flag.String("addr", "127.0.0.1:8127", "HTTP listen address for SSE")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *transport, *addr); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, transport, addr string) error {
	local, err := configenv.Load(".env")
	if err != nil {
		return err
	}
	server := imagesmcp.NewServer(local.Get("UNSPLASH_ACCESS_KEY"))
	switch transport {
	case "stdio":
		if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
		return nil
	case "sse":
		httpServer := &http.Server{
			Addr: addr, Handler: imagesmcp.SSEHandler(server),
			ReadHeaderTimeout: 5 * time.Second,
			BaseContext:       func(net.Listener) context.Context { return ctx },
		}
		stopped := make(chan error, 1)
		go func() { stopped <- httpServer.ListenAndServe() }()
		select {
		case err := <-stopped:
			return err
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return httpServer.Shutdown(shutdown)
		}
	default:
		return fmt.Errorf("unsupported MCP transport %q", transport)
	}
}
