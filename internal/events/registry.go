package events

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/flagon-io/harbinger/internal/scope"
)

// CoreNamespaces are the nouns the platform's own events begin with, which no app may take as its key.
var CoreNamespaces = []string{"workspace", "user", "app", "webhook", "record", "billing", "message", "consent",
	"payment"}

// Registered is a type as the registry holds it: its declaration, and the producer that records it.
type Registered struct {
	Declaration
	Source string
}

// Registry is every event type the process's services record, registered as the process starts: the process won't
// start with a type declared twice, outside its producer's namespaces, or public without a scope in the catalog.
type Registry struct {
	mu         sync.Mutex
	types      map[string]Registered // by name@version
	names      map[string]string     // a name's producer
	namespaces map[string]string     // a namespace's producer
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{types: map[string]Registered{}, names: map[string]string{}, namespaces: map[string]string{}}
}

// Register adds the types source records, under namespaces, which are source's alone: every type's name begins with
// one of them.
func (r *Registry) Register(source string, namespaces []string, types ...Declaration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ns := range namespaces {
		if owner, ok := r.namespaces[ns]; ok && owner != source {
			return fmt.Errorf("events: namespace %s is %s's and %s's", ns, owner, source)
		}
	}
	seen := map[string]bool{}
	for _, t := range types {
		if err := t.check(); err != nil {
			return err
		}
		if seen[t.key()] {
			return fmt.Errorf("events: %s is declared twice", t.key())
		}
		seen[t.key()] = true
		ns, _, _ := strings.Cut(t.Name, ".")
		if !slices.Contains(namespaces, ns) {
			return fmt.Errorf("events: %s is outside %s's namespaces (%s)", t.Name, source, strings.Join(namespaces, ", "))
		}
		if _, dup := r.types[t.key()]; dup {
			return fmt.Errorf("events: %s is declared twice", t.key())
		}
		if owner, ok := r.names[t.Name]; ok && owner != source {
			return fmt.Errorf("events: %s is recorded by %s and %s", t.Name, owner, source)
		}
		if t.Scope != "" {
			if _, ok := scope.Lookup(t.Scope); !ok {
				return fmt.Errorf("events: %s's scope %s isn't in the catalog", t.Name, t.Scope)
			}
		}
	}
	for _, ns := range namespaces {
		r.namespaces[ns] = source
	}
	for _, t := range types {
		r.types[t.key()] = Registered{Declaration: t, Source: source}
		r.names[t.Name] = source
	}
	return nil
}

// Types are every registered type, by name and version.
func (r *Registry) Types() []Registered {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Registered, 0, len(r.types))
	for _, t := range r.types {
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b Registered) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version))
	})
	return out
}
