package main

import (
	"testing"

	"github.com/coenddt/go-store/workflow"
)

func TestWorkflowRegistryReplaceAcceptsControlPlaneVersionsWithoutDDL(t *testing.T) {
	registry := workflow.NewRegistry(nil, nil)
	first := map[string]any{"name": "flow", "steps": []any{
		map[string]any{"op": "fail", "message": "v1"},
	}}
	second := map[string]any{"name": "flow", "steps": []any{
		map[string]any{"op": "fail", "message": "v2"},
	}}
	if err := registry.Register(first); err != nil {
		t.Fatal(err)
	}
	if err := registry.Replace(second); err != nil {
		t.Fatalf("control-plane replace: %v", err)
	}
	got, err := registry.Get("flow", nil)
	if err != nil {
		t.Fatal(err)
	}
	steps := got["steps"].([]any)
	if steps[0].(map[string]any)["message"] != "v2" {
		t.Fatalf("active definition was not replaced: %+v", got)
	}
}
