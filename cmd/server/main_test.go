package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestRunListenError(t *testing.T) {
	done := make(chan error, 1)
	go func() {
		done <- run([]string{"--addr", "bad-addr", "--skills", "../../skills.json"}, new(bytes.Buffer))
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected Run to return a listen error")
		}
		if !strings.Contains(err.Error(), "listen bad-addr") {
			t.Fatalf("expected wrapped listen error, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return for invalid address")
	}
}

func TestParseFlagsDefaults(t *testing.T) {
	o, err := parseFlags(nil, new(bytes.Buffer))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if o.addr != "127.0.0.1:8080" {
		t.Fatalf("expected default addr 127.0.0.1:8080, got %q", o.addr)
	}
	if o.skills != "skills.json" {
		t.Fatalf("expected default skills skills.json, got %q", o.skills)
	}
	if o.state != "data/state.json" {
		t.Fatalf("expected default state data/state.json, got %q", o.state)
	}
	if o.agentConfig != "data/agent.json" {
		t.Fatalf("expected default agent-config data/agent.json, got %q", o.agentConfig)
	}
}

func TestParseFlagsOverrides(t *testing.T) {
	o, err := parseFlags([]string{
		"--addr", "127.0.0.1:9090",
		"--skills", "/tmp/skills.json",
		"--state", "/tmp/state.json",
		"--agent-config", "/tmp/agent.json",
	}, new(bytes.Buffer))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if o.addr != "127.0.0.1:9090" {
		t.Fatalf("expected overridden addr 127.0.0.1:9090, got %q", o.addr)
	}
	if o.skills != "/tmp/skills.json" {
		t.Fatalf("expected overridden skills, got %q", o.skills)
	}
	if o.state != "/tmp/state.json" {
		t.Fatalf("expected overridden state, got %q", o.state)
	}
	if o.agentConfig != "/tmp/agent.json" {
		t.Fatalf("expected overridden agent-config, got %q", o.agentConfig)
	}
}

func TestParseFlagsUnknownFlag(t *testing.T) {
	var buf bytes.Buffer
	_, err := parseFlags([]string{"--bogus=1"}, &buf)
	if err == nil {
		t.Fatal("expected error for unknown flag")
	}
	if !strings.Contains(err.Error(), "not defined") {
		t.Fatalf("expected unknown-flag error, got %v", err)
	}
	// Usage writer is wired; the important assertion is that an error is returned.
}
