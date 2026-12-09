package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/agent"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
	api "github.com/alexbruno/go-beyond-your-stack-starter/internal/http"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/service"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/storage"
)

// options holds the parsed command-line flags for the server.
type options struct {
	addr        string
	skills      string
	state       string
	agentConfig string
}

// parseFlags parses command-line arguments into an options struct. It uses a
// dedicated FlagSet (ContinueOnError) so callers can distinguish flag errors
// from other failures without calling os.Exit.
func parseFlags(args []string, usage io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	fs.SetOutput(usage)
	fs.StringVar(&o.addr, "addr", "127.0.0.1:8080", "bind address")
	fs.StringVar(&o.skills, "skills", "skills.json", "path to the skills taxonomy file")
	fs.StringVar(&o.state, "state", "data/state.json", "path to the JSON state file")
	fs.StringVar(&o.agentConfig, "agent-config", "data/agent.json", "path to the AI agent configuration file")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	return o, nil
}

// run wires the service and starts the HTTP server. It is kept separate from
// main so the flag-parsing seam can be tested without starting a listener.
func run(args []string, stderr io.Writer) error {
	o, err := parseFlags(args, stderr)
	if err != nil {
		return err
	}

	tax, err := domain.LoadTaxonomy(o.skills)
	if err != nil {
		return fmt.Errorf("taxonomy: %w", err)
	}

	store := storage.NewFileStore(o.state)
	svc, err := service.NewService(store, tax)
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}

	// Agent configuration store. Missing/corrupt config degrades to "not
	// configured" with a safe log line; it never blocks startup.
	agentStore := agent.NewFileConfigStore(o.agentConfig)
	if _, _, err := agentStore.Load(); err != nil {
		log.Printf("agent: config load warning: %v", err)
	}
	agentSvc := agent.NewService(agentStore, tax)

	mux := api.New(svc, tax, agentSvc)
	ctx, cancel := api.SignalContext()
	defer cancel()

	log.Printf("skills=%s state=%s agent-config=%s", o.skills, o.state, o.agentConfig)
	if err := api.Run(ctx, o.addr, mux); err != nil {
		return fmt.Errorf("server: %w", err)
	}
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		log.Fatalf("%v", err)
	}
}
