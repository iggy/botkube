package x

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/iggy/botkube/internal/executor/x/state"
	"github.com/iggy/botkube/internal/executor/x/template"
	"github.com/iggy/botkube/pkg/api"
)

// Render is an interface that knows how to render a given command output.
type Render interface {
	// RenderMessage receives command output and a template and produce a final message.
	RenderMessage(cmd, output string, state *state.Container, msgCtx *template.Template) (api.Message, error)
}

// Renderer provides functionality to render command output in requested format.
type Renderer struct {
	mux      sync.RWMutex
	renderer map[string]Render
}

// NewRenderer returns a new Renderer instance.
func NewRenderer() *Renderer {
	return &Renderer{
		renderer: map[string]Render{},
	}
}

func (r *Renderer) Register(name string, render Render) error {
	r.mux.Lock()
	defer r.mux.Unlock()

	_, found := r.renderer[name]
	if found {
		return fmt.Errorf("conflicts: %q was already registered", name)
	}
	r.renderer[name] = render
	return nil
}

func (r *Renderer) RegisterAll(in map[string]Render) error {
	for name, fn := range in {
		err := r.Register(name, fn)
		if err != nil {
			return err
		}
	}
	return nil
}

// Get return renderer for a given output
func (r *Renderer) Get(output string) (Render, error) {
	r.mux.RLock()
	defer r.mux.RUnlock()

	printer, found := r.renderer[output]
	if found {
		return printer, nil
	}
	for key := range maps.Keys(r.renderer) {
		matched, err := regexp.MatchString(key, output)
		if err != nil {
			continue
		}
		if matched {
			return r.renderer[key], nil
		}
	}
	return nil, fmt.Errorf("formatter %q is not available, allowed formatters %q", output, r.availablePrinters())
}

func (r *Renderer) availablePrinters() string {
	return strings.Join(slices.Sorted(maps.Keys(r.renderer)), " | ")
}
