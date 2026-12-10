package webhooks

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/services/webhooks/internal/store"
)

// Webhooks follows every producer's public events (docs/engineering/events.md#what-changes-where), one subscription
// to each: for each event in a workspace, every active endpoint there subscribed to its type gets a delivery, unique
// by endpoint and event, and its job, in the subscription's transaction. Delivery, signing and retries are then as
// any delivery's (deliver.go).

// Producer is a service whose public events webhooks delivers: its log, from its client, and every type it declares.
type Producer struct {
	// Source is its log, from its client: tenantsclient.Events().
	Source events.Source
	// Types are its declarations; only the public ones are delivered, and listed by GET /webhook-event-types.
	Types []events.Declaration
}

// WithProducers returns the service following these producers' public events, and listing them in its catalog.
func (s *Service) WithProducers(ps ...Producer) *Service {
	s.producers = ps
	return s
}

// public is every public type the producers declare.
func (s *Service) public() []events.Declaration {
	var out []events.Declaration
	for _, p := range s.producers {
		for _, t := range p.Types {
			if t.Visibility == events.Public {
				out = append(out, t)
			}
		}
	}
	return out
}

// EventFollower implements service.Consumer: a subscription to each producer's public types.
func (s *Service) EventFollower() *events.Follower {
	s.followerOnce.Do(func() {
		var subs []events.Subscription
		for _, p := range s.producers {
			var types []events.Declaration
			for _, t := range p.Types {
				if t.Visibility == events.Public {
					types = append(types, t)
				}
			}
			if len(types) == 0 {
				continue
			}
			subs = append(subs, events.Subscription{Name: Name + ".deliveries." + p.Source.Name(), Source: p.Source,
				Types: types, Handle: s.deliverEvent})
		}
		s.follower = events.NewFollower(s.pool, Name, subs...)
	})
	return s.follower
}

// deliverEvent makes a delivery of e, and its job, for every active endpoint in e's workspace subscribed to its
// type, in tx, the subscription's: once each, however often e is applied.
func (s *Service) deliverEvent(ctx context.Context, tx pgx.Tx, e events.Event) error {
	if e.Workspace == uuid.Nil() || !s.newest(e) {
		return nil // a person's or the platform's, no workspace's webhooks; or an older version, beside the newest
	}
	payload, err := eventPayload(e)
	if err != nil {
		return events.Permanent(err)
	}
	q := store.New(tx)
	endpoints, err := q.EndpointsFor(ctx, e.Type)
	if err != nil || len(endpoints) == 0 {
		return err
	}
	now := s.now()
	for _, endpoint := range endpoints {
		d, err := q.CreateEventDelivery(ctx, store.CreateEventDeliveryParams{EndpointID: endpoint, EventID: e.ID,
			EventType: e.Type, Payload: payload, NextAttemptAt: &now})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue // already made, when e was applied before
			}
			return err
		}
		if err := scheduleDelivery(ctx, tx, e.Workspace, d.ID); err != nil {
			return err
		}
	}
	return nil
}

// newest is whether e is in the newest version of its type the producers declare: a producer changing a payload
// records its new version beside the old for a while, and a webhook, subscribed to the name, is sent the newest.
func (s *Service) newest(e events.Event) bool {
	for _, t := range s.public() {
		if t.Name == e.Type && t.Version > e.Version {
			return false
		}
	}
	return true
}

// eventPayload is e's body as webhooks send it, in the shape Standard Webhooks suggests (its type, a timestamp, its
// data) with the rest of its envelope beside them: its ID, version, workspace, actor, subject and what else it
// concerns. Never where it sits in the log, or the request that caused it: those are the platform's.
func eventPayload(e events.Event) (string, error) {
	raw, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(raw, &fields); err != nil {
		return "", err
	}
	for _, internal := range []string{"position", "source", "request_id", "traceparent"} {
		delete(fields, internal)
	}
	fields["timestamp"] = fields["occurred_at"]
	body, err := json.Marshal(fields, json.Deterministic(true)) // signed as it's stored
	if err != nil {
		return "", fmt.Errorf("webhooks: %s's body: %w", e.Type, err)
	}
	return string(body), nil
}

// catalogTypes is the catalog's public event types, as EventType, by name.
func (s *Service) catalogTypes() []EventType {
	out := []EventType{}
	for _, t := range s.public() {
		if slices.ContainsFunc(out, func(o EventType) bool { return o.Name == t.Name }) {
			continue // another version of a type already listed: a webhook subscribes to the name
		}
		out = append(out, EventType{Name: t.Name, Description: strings.TrimSpace(t.Description), Scope: t.Scope})
	}
	return out
}
