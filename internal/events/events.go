// Package events is how a service tells others what happened (docs/engineering/events.md#events): an event is
// recorded in the change's own transaction, so it exists exactly when the change commits, and is never undone (a
// change reversed is a new event).
//
//   - A type is declared once, in its producer's client package (Type), with its payload's Go type, and registered
//     with the process (Registry), which refuses one declared twice, outside its producer's namespaces, or public
//     without a scope in the catalog.
//   - Recording one (Type.Record) writes it to the service's event outbox, in its schema (Migrations), in the
//     transaction's workspace, with the subject's next version: a row per subject, locked by the write, so a subject's
//     events are numbered, and reach the log, in the order their changes committed.
//   - The relay (Log.Run) moves committed events into the log, each given its position: dense, gap-free, in the order
//     they're moved, one replica at a time. Every follower reads one order, and a cursor never skips an event.
//   - The log keeps Retention, in a ring of daily partitions (Ring) emptied once past it; the newest position emptied
//     is the horizon, and a read from behind it is ErrGone rather than a silent gap.
//   - A follower reads the log through the producer's client (Source): in one process the call is handed to the
//     producer's feed (Log.Feed), split it goes over the network, the same either way.
package events

import (
	"context"
	"embed"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"regexp"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/requestid"
	"github.com/flagon-io/harbinger/internal/typeid"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed follower_migrations/*.sql
var followerMigrations embed.FS

// Migrations is a producer's tables, made in schema, a service's, before the service's own: its event outbox, its
// log, and its subjects' versions.
func Migrations(schema string) migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: schema, FS: sub, Component: "events"}
}

// FollowerMigrations is a follower's tables, made in schema, a service's, before the service's own: its
// subscriptions' cursors and the events it parked.
func FollowerMigrations(schema string) migrate.Source {
	sub, err := fs.Sub(followerMigrations, "follower_migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: schema, FS: sub, Component: "event_subscriptions"}
}

// MaxData is the largest payload an event may carry, as JSON: IDs and the state a follower needs, never a document.
const MaxData = 64 << 10

// Visibility says who may follow a type of event.
type Visibility string

// The visibilities.
const (
	// Internal is for the platform's services alone.
	Internal Visibility = "internal"
	// Public is also for webhooks and installed apps, holding its scope.
	Public Visibility = "public"
)

// Type is an event type, declared once in its producer's client package, with its payload's Go type: what followers
// import and decode into. A breaking change to a payload is a new version, declared beside the old.
type Type[T any] struct {
	// Name is <namespace>.<resource>.<action>, its action in the past tense (workspace.member.removed), or
	// <namespace>.<action> for the namespace's own resource (workspace.created).
	Name string
	// Version is the payload's schema version, from 1.
	Version int
	// Subject is the kind of thing it's about, as the envelope names it before the subject's ID: member.
	Subject string
	// Scope is what a subscriber needs to receive it (internal/scope): required of a public type, empty for an
	// internal one.
	Scope string
	// Visibility is who may follow it.
	Visibility Visibility
	// Description says what happened, for the event catalog.
	Description string
}

// Declaration is a type as the registry and the log hold it, its payload's Go type with it.
type Declaration struct {
	Name        string
	Version     int
	Subject     string
	Scope       string
	Visibility  Visibility
	Description string
	Payload     reflect.Type
}

// Declared is the type as the registry holds it.
func (t Type[T]) Declared() Declaration {
	return Declaration{Name: t.Name, Version: t.Version, Subject: t.Subject, Scope: t.Scope, Visibility: t.Visibility,
		Description: t.Description, Payload: reflect.TypeFor[T]()}
}

// key is a declaration's name and version, which together are one schema.
func (d Declaration) key() string { return fmt.Sprintf("%s@%d", d.Name, d.Version) }

var (
	namePattern    = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){1,2}$`)
	subjectPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// check reports what's wrong with a declaration on its own, before the registry compares it with others.
func (d Declaration) check() error {
	switch {
	case !namePattern.MatchString(d.Name):
		return fmt.Errorf("events: %q isn't <namespace>[.<resource>].<action>, lowercase", d.Name)
	case d.Version < 1:
		return fmt.Errorf("events: %s's version is %d: versions start at 1", d.Name, d.Version)
	case !subjectPattern.MatchString(d.Subject):
		return fmt.Errorf("events: %s's subject %q isn't a lowercase kind", d.Name, d.Subject)
	case d.Description == "":
		return fmt.Errorf("events: %s has no description", d.Name)
	case d.Visibility != Internal && d.Visibility != Public:
		return fmt.Errorf("events: %s's visibility is %q: internal or public", d.Name, d.Visibility)
	case d.Visibility == Public && d.Scope == "":
		return fmt.Errorf("events: %s is public without a scope", d.Name)
	case d.Payload == nil || d.Payload.Kind() != reflect.Struct:
		return fmt.Errorf("events: %s's payload isn't a struct", d.Name)
	}
	return nil
}

// Ref is a typed ID (internal/typeid): what an event is about, and what else it concerns.
type Ref interface {
	Prefix() string
	UUID() uuid.UUID
}

// ActorKind is the kind of who did what an event records.
type ActorKind string

// The kinds of actor. A follower meeting a kind it doesn't know treats it as system: kinds are added, never changed.
const (
	ActorUser                 ActorKind = "user"
	ActorApp                  ActorKind = "app"
	ActorInstallation         ActorKind = "installation"
	ActorWorkspaceAccessToken ActorKind = "workspace_access_token"
	ActorOperator             ActorKind = "operator"
	ActorWorkflow             ActorKind = "workflow"
	ActorSystem               ActorKind = "system"
)

// actorPrefixes are each kind's ID's prefix, for the envelope.
var actorPrefixes = map[ActorKind]string{ActorUser: "user", ActorApp: "app", ActorInstallation: "install",
	ActorWorkspaceAccessToken: "wat", ActorOperator: "user", ActorWorkflow: "workflow"}

// Actor is who did it: a person, an app acting for one (User is the person), an installation, a workspace's access
// token, an operator of the install, a workflow (User is the member who owns it, Run its run), or the system (no ID).
type Actor struct {
	Kind ActorKind
	ID   uuid.UUID
	// User is the person an app acted for, or who owns the workflow that acted; zero for any other kind.
	User uuid.UUID
	// Run is the workflow's run that acted, and Chain the workflows whose runs led to it, oldest first, ending with
	// its own: what a follower starting workflows reads, so none starts on its own changes, and a chain stops at a
	// depth. Zero for any other kind.
	Run   uuid.UUID
	Chain []uuid.UUID
}

type actorKey struct{}

// WithActor is ctx with a as the actor of the events recorded in it: for work no request's principal did (a job, the
// payment provider's word, a directory sync), where the principal isn't the one to credit.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// actorFrom is who's doing what ctx carries: one set with WithActor, else the request's principal, else the system.
func actorFrom(ctx context.Context) Actor {
	if a, ok := ctx.Value(actorKey{}).(Actor); ok {
		return a
	}
	p, ok := auth.PrincipalFrom(ctx)
	switch {
	case !ok:
		return Actor{Kind: ActorSystem}
	case p.Kind == credential.OperatorSession:
		return Actor{Kind: ActorOperator, ID: p.User}
	case p.AsWorkflow():
		return Actor{Kind: ActorWorkflow, ID: p.Workflow.ID, User: p.Workflow.Owner, Run: p.Workflow.Run,
			Chain: slices.Clone(p.Workflow.Chain)}
	case p.AsInstallation():
		return Actor{Kind: ActorInstallation, ID: p.Installation}
	case p.AsWorkspace():
		return Actor{Kind: ActorWorkspaceAccessToken, ID: p.CredentialID}
	case p.App != uuid.Nil():
		return Actor{Kind: ActorApp, ID: p.App, User: p.User}
	case p.User != uuid.Nil():
		return Actor{Kind: ActorUser, ID: p.User}
	}
	return Actor{Kind: ActorSystem}
}

// storedActor is an actor as the log keeps it: UUIDs, made TypeIDs on the way out.
type storedActor struct {
	Kind  ActorKind   `json:"kind"`
	ID    *uuid.UUID  `json:"id,omitzero"`
	User  *uuid.UUID  `json:"user_id,omitzero"`
	Run   *uuid.UUID  `json:"run_id,omitzero"`
	Chain []uuid.UUID `json:"chain,omitempty"`
}

func (a Actor) stored() storedActor {
	s := storedActor{Kind: a.Kind, Chain: a.Chain}
	if a.ID != uuid.Nil() {
		s.ID = &a.ID
	}
	if a.User != uuid.Nil() {
		s.User = &a.User
	}
	if a.Run != uuid.Nil() {
		s.Run = &a.Run
	}
	return s
}

// actor is the actor as stored.
func (s storedActor) actor() Actor {
	a := Actor{Kind: s.Kind, Chain: s.Chain}
	if s.ID != nil {
		a.ID = *s.ID
	}
	if s.User != nil {
		a.User = *s.User
	}
	if s.Run != nil {
		a.Run = *s.Run
	}
	return a
}

// ErrUndeclared is recording a type the log wasn't made with: every event a service records is declared, so the
// registry, the catalog and the docs know it.
var ErrUndeclared = errors.New("events: a type the log wasn't made with")

// Record writes an event of type t about subject to l's event outbox in tx, in the transaction's workspace (or none),
// after the change it describes, and returns the subject's version it carries. The subject's version is the next of
// its own, kept in a row per subject that this locks: a second change to the subject records its event only once the
// first has committed, so a subject's events reach the log, and every follower, in the order their changes committed.
// related are the other things it concerns, each named by its ID's prefix (user_id). tx must be one internal/database
// opened: its commit wakes the relay, and any other is database.ErrNoHooks.
func (t Type[T]) Record(ctx context.Context, tx pgx.Tx, l *Log, subject Ref, data T, related ...Ref) (int64, error) {
	d := t.Declared()
	if l.types[d.key()] == nil {
		return 0, fmt.Errorf("%w: %s in %s", ErrUndeclared, d.key(), l.schema)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if len(raw) > MaxData {
		return 0, fmt.Errorf("events: %s's payload is %d bytes, over %d", t.Name, len(raw), MaxData)
	}
	if subject == nil || subject.UUID() == uuid.Nil() {
		return 0, fmt.Errorf("events: %s needs its subject's ID", t.Name)
	}
	subjects := map[string]uuid.UUID{}
	for _, r := range related {
		subjects[r.Prefix()+"_id"] = r.UUID()
	}
	rawSubjects, err := json.Marshal(subjects)
	if err != nil {
		return 0, err
	}
	actor, err := json.Marshal(actorFrom(ctx).stored())
	if err != nil {
		return 0, err
	}
	// Registered before the write, so a transaction that can't wake the relay writes nothing.
	if err := database.OnCommit(tx, l.wake); err != nil {
		return 0, err
	}
	label := t.Subject + "/" + typeid.Encode(subject.Prefix(), subject.UUID())
	var version int64
	err = tx.QueryRow(ctx, `INSERT INTO `+l.versions+` (subject, subject_id, version) VALUES ($1, $2, 1)
		ON CONFLICT (tenant_id, subject_id, subject) DO UPDATE SET version = `+l.versions+`.version + 1
		RETURNING version`, t.Subject, subject.UUID()).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("events: the subject's version: %w", err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO `+l.outbox+` (id, type, version, subject, subject_id, subject_version,
		subjects, actor, data, request_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		uuid.NewV7(), t.Name, t.Version, label, subject.UUID(), version, rawSubjects, actor, raw, requestid.From(ctx))
	if err != nil {
		return 0, err
	}
	return version, nil
}

// Position is an event's place in its producer's log: from 1, dense and gap-free.
type Position int64

// Event is one event as a follower reads it: the envelope, its data still raw.
type Event struct {
	ID       uuid.UUID
	Type     string
	Version  int
	Source   string
	Position Position
	// Workspace is the workspace it happened in, zero for one that's a person's or the platform's.
	Workspace uuid.UUID
	Actor     Actor
	// Subject is what it's about, as kind and typed ID (member/user_01kc…), and SubjectID that ID.
	Subject        string
	SubjectID      uuid.UUID
	SubjectVersion int64
	// Subjects are the other things it concerns, by name (user_id).
	Subjects    map[string]uuid.UUID
	OccurredAt  time.Time
	RequestID   string
	Traceparent string
	Data        jsontext.Value
}

// ErrWrongType is decoding an event as a type it isn't, or a version it isn't.
var ErrWrongType = errors.New("events: the event isn't that type and version")

// Decode reads e's data as t's payload, refusing another type or version.
func Decode[T any](t Type[T], e Event) (T, error) {
	var out T
	if e.Type != t.Name || e.Version != t.Version {
		return out, fmt.Errorf("%w: %s@%d as %s@%d", ErrWrongType, e.Type, e.Version, t.Name, t.Version)
	}
	err := json.Unmarshal(e.Data, &out)
	return out, err
}
