package main

import (
	"slices"
	"testing"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/services/identity"
)

// Every service that records public events is one workflows and webhooks follow, through its client: producing names
// it, producers reads its log, and the types they offer are the ones it records.
func TestEveryProducerIsFollowed(t *testing.T) {
	t.Parallel()
	p := newPlatform(nil, nil, identity.PwnedPasswords{})
	var public []string
	for _, svc := range p.services() {
		pr, ok := svc.(service.Producer)
		if !ok {
			continue
		}
		if slices.ContainsFunc(pr.EventLog().Types(), func(d events.Declaration) bool {
			return d.Visibility == events.Public
		}) {
			public = append(public, svc.Name())
		}
	}
	slices.Sort(public)
	if !slices.Equal(public, producing) {
		t.Errorf("services recording public events %v, producing %v: list each in producing and producers", public,
			producing)
	}
	followed := p.producers()
	if len(followed) != len(producing) {
		t.Fatalf("producers has %d logs, producing names %d", len(followed), len(producing))
	}
	for i, pr := range followed {
		if pr.Source.Name() != producing[i] {
			t.Errorf("producers[%d] reads %s's log, producing names %s there", i, pr.Source.Name(), producing[i])
		}
	}
}
