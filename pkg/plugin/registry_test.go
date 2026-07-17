package plugin

import (
	"context"
	"reflect"
	"testing"
)

type nopPlugin struct{ name string }

func (p *nopPlugin) Info() Info                       { return Info{Name: p.name, Version: "0.0.1"} }
func (p *nopPlugin) Start(context.Context, Env) error { return nil }
func (p *nopPlugin) Stop(context.Context) error       { return nil }

func TestRegistryRegisterAndLookup(t *testing.T) {
	t.Parallel()

	reg := NewRegistry()
	factory := func() Plugin { return &nopPlugin{name: "demo"} }

	if err := reg.Register("demo", factory); err != nil {
		t.Fatalf("Register() error: %v", err)
	}

	got, ok := reg.Lookup("demo")
	if !ok {
		t.Fatal("expected factory to be found")
	}
	if info := got().Info(); info.Name != "demo" {
		t.Fatalf("unexpected plugin info: %+v", info)
	}

	if _, ok := reg.Lookup("missing"); ok {
		t.Fatal("expected missing plugin to not be found")
	}
}

func TestRegistryRegisterErrors(t *testing.T) {
	t.Parallel()

	reg := NewRegistry()
	factory := func() Plugin { return &nopPlugin{name: "demo"} }

	if err := reg.Register("  ", factory); err == nil {
		t.Fatal("expected error for empty name")
	}
	if err := reg.Register("demo", nil); err == nil {
		t.Fatal("expected error for nil factory")
	}
	if err := reg.Register("demo", factory); err != nil {
		t.Fatalf("Register() error: %v", err)
	}
	if err := reg.Register("demo", factory); err == nil {
		t.Fatal("expected error for duplicate name")
	}
}

func TestRegistryNames(t *testing.T) {
	t.Parallel()

	reg := NewRegistry()
	for _, name := range []string{"zeta", "alpha", "mid"} {
		if err := reg.Register(name, func() Plugin { return &nopPlugin{name: name} }); err != nil {
			t.Fatalf("Register(%s) error: %v", name, err)
		}
	}

	if got := reg.Names(); !reflect.DeepEqual(got, []string{"alpha", "mid", "zeta"}) {
		t.Fatalf("unexpected names: %v", got)
	}
}
