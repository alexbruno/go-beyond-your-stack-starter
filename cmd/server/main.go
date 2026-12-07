package main

import (
	"flag"
	"log"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
	api "github.com/alexbruno/go-beyond-your-stack-starter/internal/http"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/service"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/storage"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "bind address")
	skills := flag.String("skills", "skills.json", "path to the skills taxonomy file")
	state := flag.String("state", "data/state.json", "path to the JSON state file")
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

	mux := api.New(svc, tax)
	ctx, cancel := api.SignalContext()
	defer cancel()

	log.Printf("skills=%s state=%s", *skills, *state)
	if err := api.Run(ctx, *addr, mux); err != nil {
		log.Fatalf("server: %v", err)
	}
}
