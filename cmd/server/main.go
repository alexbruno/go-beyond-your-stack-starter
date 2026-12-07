package main

import (
	"flag"
	"log"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/agent"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
	api "github.com/alexbruno/go-beyond-your-stack-starter/internal/http"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/service"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/storage"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "bind address")
	skills := flag.String("skills", "skills.json", "path to the skills taxonomy file")
	state := flag.String("state", "data/state.json", "path to the JSON state file")
	agentConfig := flag.String("agent-config", "data/agent.json", "path to the AI agent configuration file")
	flag.Parse()

	tax, err := domain.LoadTaxonomy(*skills)
	if err != nil {
		log.Fatalf("taxonomy: %v", err)
	}

	store := storage.NewFileStore(*state)
	svc, err := service.NewService(store, tax)
	if err != nil {
		log.Fatalf("state: %v", err)
	}

	// Agent configuration store. Missing/corrupt config degrades to "not
	// configured" with a safe log line; it never blocks startup.
	agentStore := agent.NewFileConfigStore(*agentConfig)
	if _, _, err := agentStore.Load(); err != nil {
		log.Printf("agent: config load warning: %v", err)
	}
	agentSvc := agent.NewService(agentStore, tax)

	mux := api.New(svc, tax, agentSvc)
	ctx, cancel := api.SignalContext()
	defer cancel()

	log.Printf("skills=%s state=%s agent-config=%s", *skills, *state, *agentConfig)
	if err := api.Run(ctx, *addr, mux); err != nil {
		log.Fatalf("server: %v", err)
	}
}
