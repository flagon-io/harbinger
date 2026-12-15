// Command harbinger is Harbinger's API: one binary, with a subcommand for each thing it does.
//
//	harbinger serve [--services=all | api,<service or app>,...]
//	                       serve what this process runs (SERVICES, or the flag, which wins): the API, the edge and
//	                       only public door, and the services it hosts, an app's slug naming its services (or a
//	                       bundle's, or core); any other service it reaches in the process
//	                       its <NAME>_URL names. A process without the API serves its services on INTERNAL_PORT alone
//	                       (the default command)
//	harbinger migrate      apply every hosted service's migrations, as the owner role: production's release command,
//	                       run before a deploy's new code starts
//	harbinger seed         make the seeded accounts and apps (internal/seed) as written, signing them out
//	                       (--reset, the default), or only those missing (--missing); never in production
//	harbinger release      migrate, then, where seeded accounts belong (staging), seed --missing: staging's release
//	                       command
//	harbinger emails       write the design system's email gallery (web/docs) from every hosted service's previews:
//	                       make generate
//	harbinger database-hosts
//	                       say which kind of host each database URL names (pooled, direct, local or other), never
//	                       the URL: run on a Machine, it checks the app's secrets (docs/engineering/deployment.md)
//	harbinger import-client-document <client_id>
//	                       record the metadata document on stdin as that client's, for one whose host refuses our
//	                       servers: it stands in while a live fetch fails (docs/engineering/apps.md)
//	harbinger billing preview --workspace <workspace ID>
//	                       print a workspace's month so far, on Free and on Pay as you go, projected to its end: what it
//	                       would cost where the installation doesn't bill, and nothing is charged
//	                       (docs/engineering/billing.md)
//	harbinger complimentary <workspace ID> pay-as-you-go | unlimited | none
//	                       grant a workspace capacity without payment, or take it back: an operator's, never the
//	                       workspace's own, recorded in its security log (docs/engineering/billing.md)
//	harbinger operators grant <email> --role <role> --reason <why> [--until <date>] | revoke <email> --reason <why> | list
//	                       make an account an operator of the install, change their roles, end it, or list them:
//	                       the first is made here, beside the database (docs/engineering/operators.md)
//	harbinger service-token-key <file>
//	                       make a service token key pair: the signing key into file, never printed, and the public
//	                       key on stdout (docs/engineering/deployment.md)
//	harbinger reseal       seal again, under ENCRYPTION_KEY's first key, every secret another of its keys sealed, so
//	                       those after the first can be removed (docs/engineering/secrets.md)
//	harbinger healthcheck [--internal]
//	                       ask this machine's API (PORT), or with --internal its internal listener (INTERNAL_PORT),
//	                       for /livez, for a container's health check (the image has no shell or curl), and exit 0
//	                       if it answers 200
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/errortracking"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/geo"
	"github.com/flagon-io/harbinger/internal/geoip"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/metering"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/purge"
	"github.com/flagon-io/harbinger/internal/ratelimit"
	engine "github.com/flagon-io/harbinger/internal/routing"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/secretbox"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/signing"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/sudogate"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/activity"
	activityclient "github.com/flagon-io/harbinger/services/activity/client"
	"github.com/flagon-io/harbinger/services/agreements"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	"github.com/flagon-io/harbinger/services/ai"
	aiclient "github.com/flagon-io/harbinger/services/ai/client"
	"github.com/flagon-io/harbinger/services/applicationrecords"
	applicationrecordsclient "github.com/flagon-io/harbinger/services/applicationrecords/client"
	"github.com/flagon-io/harbinger/services/apps"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/billing"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
	"github.com/flagon-io/harbinger/services/catalog"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	"github.com/flagon-io/harbinger/services/connectors"
	"github.com/flagon-io/harbinger/services/contacts"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	"github.com/flagon-io/harbinger/services/customers"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/documents"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
	"github.com/flagon-io/harbinger/services/documents/typeset"
	"github.com/flagon-io/harbinger/services/exports"
	"github.com/flagon-io/harbinger/services/fieldservice"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	filesservice "github.com/flagon-io/harbinger/services/files"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
	"github.com/flagon-io/harbinger/services/identity"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/invoicing"
	invoicingclient "github.com/flagon-io/harbinger/services/invoicing/client"
	"github.com/flagon-io/harbinger/services/messaging"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	"github.com/flagon-io/harbinger/services/objects"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/payments"
	paymentsclient "github.com/flagon-io/harbinger/services/payments/client"
	"github.com/flagon-io/harbinger/services/places"
	placesclient "github.com/flagon-io/harbinger/services/places/client"
	"github.com/flagon-io/harbinger/services/quotes"
	quotesclient "github.com/flagon-io/harbinger/services/quotes/client"
	"github.com/flagon-io/harbinger/services/records"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
	"github.com/flagon-io/harbinger/services/reporting"
	"github.com/flagon-io/harbinger/services/routing"
	routingclient "github.com/flagon-io/harbinger/services/routing/client"
	"github.com/flagon-io/harbinger/services/sales"
	salesclient "github.com/flagon-io/harbinger/services/sales/client"
	"github.com/flagon-io/harbinger/services/scheduling"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
	"github.com/flagon-io/harbinger/services/search"
	"github.com/flagon-io/harbinger/services/tasks"
	tasksclient "github.com/flagon-io/harbinger/services/tasks/client"
	"github.com/flagon-io/harbinger/services/tenants"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/webhooks"
	workflowsservice "github.com/flagon-io/harbinger/services/workflows"
)

// platform is the services the API runs, every one but services/example (the reference no environment runs), each on
// its pool as the app role, sender sends their email, and pwned checks new passwords against known breaches. The
// pools, sender and pwned are empty where nothing is queried or sent: migrating, and writing the OpenAPI document, and
// a service another process runs.
type platform struct {
	identity *identity.Service
	tenants  *tenants.Service
	webhooks *webhooks.Service
	apps     *apps.Service
	billing  *billing.Service
	ai       *ai.Service
	// connectors connects workspaces and their members to other systems: calendars, contacts.
	connectors *connectors.Service
	// contacts, customers and catalog are foundation apps: every workspace has them; scheduling is one too.
	contacts   *contacts.Service
	customers  *customers.Service
	catalog    *catalog.Service
	scheduling *scheduling.Service
	// messaging is the core's messaging: email and texts to the people a workspace deals with, and their consent.
	messaging *messaging.Service
	// sales is the Sales app, a first-party app a workspace installs.
	sales   *sales.Service
	exports *exports.Service
	// agreements is the Agreements foundation app: service agreements and the occurrences they promise.
	agreements *agreements.Service
	objects    *objects.Service
	records    *records.Service
	// applicationRecords keeps regulated application records, a core record type.
	applicationRecords *applicationrecords.Service
	// places is the core's addresses: each place once in a workspace, with its stored point, precision and source.
	places *places.Service
	// routing is the Routing app: territories, and days planned into each technician's route.
	routing *routing.Service
	// fieldservice is an installable app: its operations answer only in a workspace that installed it.
	fieldservice *fieldservice.Service
	// payments is the core's payments: a workspace's provider account, methods on file, payments and refunds.
	payments *payments.Service
	// invoicing is the Invoicing foundation app: invoices, payments applied, credit notes, autopay.
	invoicing *invoicing.Service
	// quotes is the Quotes app, installable as Field service is: accepting a quote makes agreements and jobs.
	quotes *quotes.Service
	// documents renders documents from templates and their data into PDFs, kept in Files write-once.
	documents *documents.Service
	// tasks and activity are a record's life, with records' tags (docs/engineering/records-life.md): tasks, and
	// comments and the timeline, on a record of any object.
	tasks    *tasks.Service
	activity *activity.Service
	// files keeps the files attached to any record, in the private bucket.
	files *filesservice.Service
	// workflows is when something happens, or a date comes, what's done, without code.
	workflows *workflowsservice.Service
	// reporting is the core's dashboards and reports, built from the other services' events.
	reporting *reporting.Service
	// search is the core's saved views, each run through its object's own list as the person opening it.
	search *search.Service
	limits *ratelimit.Limiter
	// usage counts the edge's requests in each workspace, and records them to billing's ledger through its client.
	usage *metering.Tally
	// log serves the security log to those it belongs to, naming people through identity's client.
	log *securitylog.Reader
	// keys sign the service tokens this process's calls carry, and verify those of the calls it takes.
	keys servicetoken.Keys
	// remote are the services another process runs, by name: that process's internal origin (<NAME>_URL).
	remote map[string]string
	// appsClient is the edge's way to the apps service: in process, unless APPS_URL says where it runs.
	appsClient *appsclient.Client
	// tenantsClient and identityClient are the edge's ways to the tenants and identity services, the same way.
	tenantsClient  *tenantsclient.Client
	identityClient *identityclient.Client
	// billingClient is tenants' way to the billing service, the same way.
	billingClient *billingclient.Client
	// aiClient is billing's way to the ai service's model prices, the same way.
	aiClient *aiclient.Client
	// contactsClient is how Customers (and the apps on it) reach Contacts; customersClient how apps reach Customers.
	contactsClient  *contactsclient.Client
	customersClient *customersclient.Client
	// placesClient is how Customers (and every service keeping an address) reaches Places, the same way.
	placesClient *placesclient.Client
	// direct are the hosted services' databases straight to Postgres, by pool, for LISTEN alone (loadDirects): empty
	// where nothing listens.
	direct directs
	// parts are the internal clients of the services with a part of a workspace's export (internal/export), by name:
	// in process, or remote where <NAME>_URL says, as the clients above.
	parts map[string]*rpc.Client
	// objectsClient and recordsClient are how every service keeping records reaches the objects service, for an
	// object's definitions, and the records service, to check references, the same way.
	objectsClient *objectsclient.Client
	recordsClient *recordsclient.Client
	// fieldserviceClient is Routing's and Agreements' way to Field service's jobs and visits, and a record's life's to
	// jobs, the same way.
	fieldserviceClient *fieldserviceclient.Client
	// catalogClient and schedulingClient are how apps reach the Catalog and Scheduling, the same way.
	catalogClient *catalogclient.Client
	// agreementsClient is how reporting follows Agreements' events, Quotes' way to make the agreements a quote sold,
	// and Invoicing's to read what agreements bill, the same way.
	agreementsClient *agreementsclient.Client
	schedulingClient *schedulingclient.Client
	// paymentsClient and invoicingClient are how Invoicing takes payments, and how webhooks follow payments' and
	// Invoicing's events, the same way.
	paymentsClient  *paymentsclient.Client
	invoicingClient *invoicingclient.Client
	// salesClient is how a record's life reaches deals, to check them and name them; tasksClient is activity's way to
	// the tasks service's events, the same way.
	salesClient *salesclient.Client
	tasksClient *tasksclient.Client
	// filesClient is how documents keeps each document's PDF, write-once, the same way.
	filesClient *filesclient.Client
	// documentsClient is how Quotes renders an acceptance's documents, the same way.
	documentsClient *documentsclient.Client
	// quotesClient is how webhooks follow the quotes' events, the same way.
	quotesClient *quotesclient.Client
	// messagingClient is how apps and workflows send messages, the same way.
	messagingClient *messagingclient.Client
	// routingClient and applicationRecordsClient are how reporting follows their events (and fieldserviceClient's),
	// the same way.
	routingClient            *routingclient.Client
	applicationRecordsClient *applicationrecordsclient.Client
	// activityClient is how workflows and webhooks follow activity's events, the same way.
	activityClient *activityclient.Client
	// pools are the databases the services query, by pool: which one each hosted log is on, for the listener there.
	pools pools
	// gate is the operators' console's gate, which the edge checks every operator operation against: none until
	// serve loads the install's (SUDO_GATE), and with none, every operator operation is refused.
	gate *sudogate.Gate
}

// pools are the databases the services query, as the app role: a service's own (<NAME>_DATABASE_URL), by its name,
// and the install's shared one (DATABASE_URL), under "", which every other service and the rate limit use. A service
// another process runs is nil: nothing here may query it.
type pools map[string]*pgxpool.Pool

func (ps pools) of(name string) *pgxpool.Pool {
	if p, ok := ps[name]; ok {
		return p
	}
	return ps[""]
}

func (ps pools) close() {
	for _, p := range ps {
		if p != nil {
			p.Close()
		}
	}
}

// newPlatform is the platform on one shared pool, with keys of its own: for what runs every service in one process
// against one database (seeding, the tests).
func newPlatform(pool *pgxpool.Pool, sender mail.Sender, pwned identity.PwnedPasswords) platform {
	return newPlatformOn(pools{"": pool}, sender, pwned, servicetoken.Ephemeral())
}

func newPlatformOn(ps pools, sender mail.Sender, pwned identity.PwnedPasswords, keys servicetoken.Keys) platform {
	// The services that seal secrets (tenants single sign-on's client secrets, webhooks their signing secrets) do so
	// with a key of their own here: serve and reseal hand them the install's (ENCRYPTION_KEY), which every other
	// command and test never reads back.
	sealing := secretbox.Ephemeral()
	p := platform{identity: identity.New(ps.of("identity"), sender, pwned),
		tenants:  tenants.New(ps.of("tenants")).WithSecrets(sealing),
		webhooks: webhooks.New(ps.of("webhooks")).WithSecrets(sealing),
		apps:     apps.New(ps.of("apps")).WithSigner(signing.New(sealing)),
		billing:  billing.New(ps.of("billing")), ai: ai.New(ps.of("ai")),
		connectors: connectors.New(ps.of("connectors")).WithSecrets(sealing),
		contacts:   contacts.New(ps.of("contacts")), customers: customers.New(ps.of("customers")),
		catalog: catalog.New(ps.of("catalog")), scheduling: scheduling.New(ps.of("scheduling")),
		sales: sales.New(ps.of("sales")), messaging: messaging.New(ps.of("messaging")),
		exports: exports.New(ps.of("exports")), agreements: agreements.New(ps.of("agreements")),
		objects: objects.New(ps.of("objects")), records: records.New(ps.of("records")),
		applicationRecords: applicationrecords.New(ps.of(applicationrecords.Name)),
		routing:            routing.New(ps.of("routing")), fieldservice: fieldservice.New(ps.of("fieldservice")),
		payments: payments.New(ps.of("payments")), invoicing: invoicing.New(ps.of("invoicing")),
		places: places.New(ps.of("places")),
		tasks:  tasks.New(ps.of(tasks.Name)), activity: activity.New(ps.of(activity.Name)),
		files: filesservice.New(ps.of("files")), workflows: workflowsservice.New(ps.of(workflowsservice.Name)),
		quotes: quotes.New(ps.of(quotes.Name)), reporting: reporting.New(ps.of(reporting.Name)),
		documents: documents.New(ps.of(documents.Name)), search: search.New(ps.of(search.Name)),
		limits: ratelimit.New(ps[""], ratelimit.Default), usage: metering.New(nil), log: securitylog.NewReader(ps[""]),
		keys:   keys,
		remote: map[string]string{}, pools: ps}
	p.parts = map[string]*rpc.Client{"tenants": rpc.InProcess("tenants", p.tenants.Internal(), keys),
		"webhooks":  rpc.InProcess("webhooks", p.webhooks.Internal(), keys),
		"apps":      rpc.InProcess("apps", p.apps.Internal(), keys),
		"billing":   rpc.InProcess("billing", p.billing.Internal(), keys),
		"ai":        rpc.InProcess("ai", p.ai.Internal(), keys),
		"contacts":  rpc.InProcess("contacts", p.contacts.Internal(), keys),
		"customers": rpc.InProcess("customers", p.customers.Internal(), keys),
		"sales":     rpc.InProcess("sales", p.sales.Internal(), keys)}
	p.appsClient = appsclient.New(p.parts["apps"])
	p.tenantsClient = tenantsclient.New(p.parts["tenants"])
	p.identityClient = identityclient.New(rpc.InProcess("identity", p.identity.Internal(), keys))
	p.billingClient = billingclient.New(p.parts["billing"])
	p.aiClient = aiclient.New(p.parts["ai"])
	p.contactsClient = contactsclient.New(p.parts["contacts"])
	p.customersClient = customersclient.New(p.parts["customers"])
	p.placesClient = placesclient.New(rpc.InProcess("places", p.places.Internal(), keys))
	p.objectsClient = objectsclient.New(rpc.InProcess("objects", p.objects.Internal(), keys))
	p.recordsClient = recordsclient.New(rpc.InProcess("records", p.records.Internal(), keys))
	p.declareObjects()
	p.fieldserviceClient = fieldserviceclient.New(rpc.InProcess("fieldservice", p.fieldservice.Internal(), keys))
	p.catalogClient = catalogclient.New(rpc.InProcess("catalog", p.catalog.Internal(), keys))
	p.agreementsClient = agreementsclient.New(rpc.InProcess("agreements", p.agreements.Internal(), keys))
	p.schedulingClient = schedulingclient.New(rpc.InProcess("scheduling", p.scheduling.Internal(), keys))
	p.paymentsClient = paymentsclient.New(rpc.InProcess("payments", p.payments.Internal(), keys))
	p.invoicingClient = invoicingclient.New(rpc.InProcess("invoicing", p.invoicing.Internal(), keys))
	p.salesClient = salesclient.New(p.parts["sales"])
	p.tasksClient = tasksclient.New(rpc.InProcess("tasks", p.tasks.Internal(), keys))
	p.filesClient = filesclient.New(rpc.InProcess("files", p.files.Internal(), keys))
	p.documentsClient = documentsclient.New(rpc.InProcess(documents.Name, p.documents.Internal(), keys))
	p.quotesClient = quotesclient.New(rpc.InProcess("quotes", p.quotes.Internal(), keys))
	p.messagingClient = messagingclient.New(rpc.InProcess("messaging", p.messaging.Internal(), keys))
	p.routingClient = routingclient.New(rpc.InProcess("routing", p.routing.Internal(), keys))
	p.applicationRecordsClient = applicationrecordsclient.New(rpc.InProcess(applicationrecords.Name,
		p.applicationRecords.Internal(), keys))
	p.activityClient = activityclient.New(rpc.InProcess(activity.Name, p.activity.Internal(), keys))
	p.wire()
	return p
}

// declareObjects hands the objects service every object the services declare (service.Objects), each owned by its app:
// the process won't start with one that doesn't conform (fields.Conform), as no app's objects get another way in.
func (p platform) declareObjects() {
	for _, svc := range p.services() {
		if o, ok := svc.(service.Objects); ok {
			owner, objs := o.Objects()
			if _, err := p.objects.WithCatalog(owner, objs...); err != nil {
				panic(err) // a declaration in code: wrong in every environment, so fixed before it ships
			}
		}
	}
}

// wire hands each service the clients of those it calls.
func (p platform) wire() {
	p.apps.WithPeople(p.tenantsClient, teller{p.identityClient})
	p.tenants.WithPeople(p.identityClient).WithApps(p.appsClient).WithPayments(p.billingClient)
	p.identity.WithWorkspaces(p.tenantsClient).WithApps(p.appsClient)
	p.billing.WithTenants(p.tenantsClient).WithModelPrices(p.aiClient)
	p.customers.WithContacts(p.contactsClient).WithPlaces(p.placesClient)
	p.messaging.WithContacts(p.contactsClient)
	p.sales.WithRecords(p.contactsClient, p.customersClient)
	p.webhooks.WithHolds(p.tenantsClient)
	p.records.WithObjects(p.objectsClient).WithPeople(p.tenantsClient)
	p.connectors.WithMembers(p.tenantsClient)
	p.fieldservice.Using(p.customersClient, p.catalogClient, p.schedulingClient).WithObjects(p.objectsClient,
		recordsclient.Checker{Records: p.recordsClient, People: p.tenantsClient})
	p.payments.WithCustomers(p.customersClient)
	p.invoicing.Using(p.customersClient, p.catalogClient, p.paymentsClient, p.fieldserviceClient, p.agreementsClient)
	p.quotes.Using(p.customersClient, p.contactsClient, p.catalogClient, p.agreementsClient, p.fieldserviceClient,
		p.appsClient, p.tenantsClient).WithDocuments(p.documentsClient)
	p.documents.WithFiles(p.filesClient)
	p.files.WithObjects(p.objectsClient, p.recordsClient)
	p.search.WithObjects(p.objectsClient)
	p.usage.RecordTo(usageRecorder{p.billingClient})
	p.log.WithPeople(people{p.identityClient}).WithTokens(p.tenantsClient)
	p.ai.WithSetups(p.tenantsClient).WithSetupPlans(p.appsClient).WithWorkspaces(p.tenantsClient, teller{p.identityClient}).
		WithBilling(p.billingClient)
	// A workspace's export is every part's, in this order (the archive's folders); the security log's, the
	// platform's own, the exports service reads itself.
	parts := make([]export.Part, 0, len(exportParts))
	for _, name := range exportParts {
		parts = append(parts, export.Remote(name, p.parts[name]))
	}
	p.exports.WithPeople(p.identityClient, p.tenantsClient).WithParts(parts...)
	p.routing.Using(p.fieldserviceClient, p.schedulingClient)
	p.agreements.Using(p.customersClient, p.catalogClient, p.fieldserviceClient)
	lives := p.recordDirectory()
	p.records.WithDirectory(lives)
	p.tasks.WithDirectory(lives).WithMembers(p.tenantsClient)
	p.activity.WithDirectory(lives).WithMembers(p.tenantsClient).WithTasks(p.tasksClient.Events())
	p.reporting.WithSources(reporting.Sources{Agreements: p.agreementsClient.Events(),
		FieldService: p.fieldserviceClient.Events(), Routing: p.routingClient.Events(),
		ApplicationRecords: p.applicationRecordsClient.Events()}).
		WithNames(reportingNames(p.identityClient, p.schedulingClient))
	var hooks []webhooks.Producer
	var triggers []workflowsservice.Producer
	for _, pr := range p.producers() {
		hooks = append(hooks, webhooks.Producer{Source: pr.Source, Types: pr.Types})
		triggers = append(triggers, workflowsservice.Producer{Source: pr.Source, Types: pr.Types})
	}
	p.webhooks.WithProducers(hooks...)
	p.workflows.WithProducers(triggers...)
	p.tenants.WithPurgers(purged(p.services())...)
}

// producing are the services whose public events anything may follow: every one of them, so a workflow can start, and
// a webhook be sent, on whatever happens anywhere, and a service's new event is a trigger the day it ships. A service
// that records public events is listed here; TestEveryProducerIsFollowed fails otherwise.
var producing = []string{"activity", "agreements", "applicationrecords", "fieldservice", "files", "invoicing",
	"messaging", "payments", "quotes", "routing", "tasks", "tenants"}

// producer is one of producing: its log, through its client, and the types it declares.
type producer struct {
	Source events.Source
	Types  []events.Declaration
}

// producers are producing's logs and types, in its order, each through its client: in process, or at its URL.
func (p platform) producers() []producer {
	return []producer{
		{p.activityClient.Events(), activityclient.EventTypes()},
		{p.agreementsClient.Events(), agreementsclient.EventTypes()},
		{p.applicationRecordsClient.Events(), applicationrecordsclient.EventTypes()},
		{p.fieldserviceClient.Events(), fieldserviceclient.EventTypes()},
		{p.filesClient.Events(), filesclient.EventTypes()},
		{p.invoicingClient.Events(), invoicingclient.EventTypes()},
		{p.messagingClient.Events(), messagingclient.EventTypes()},
		{p.paymentsClient.Events(), paymentsclient.EventTypes()},
		{p.quotesClient.Events(), quotesclient.EventTypes()},
		{p.routingClient.Events(), routingclient.EventTypes()},
		{p.tasksClient.Events(), tasksclient.EventTypes()},
		{p.tenantsClient.Events(), tenantsclient.EventTypes()},
	}
}

// exportParts are the services with a part of a workspace's export (internal/export), each serving it on its internal
// handler, in the archive's order: each before those whose rows name its own (contacts, then customers, then sales).
var exportParts = []string{"tenants", "apps", "webhooks", "billing", "ai", "contacts", "customers", "sales"}

// calls are the services each calls, through their clients, as wire hands them over: a process hosting one must
// reach each of these, here or at its URL (config.Topology). The edge, the API's, calls identity, apps and tenants, and
// so does the security log's reader, which the API hosts: identity and tenants.
var calls = map[string][]string{
	"identity":     {"tenants", "apps"},
	"apps":         {"tenants", "identity"},
	"tenants":      {"identity", "apps", "billing"},
	"billing":      {"tenants", "ai"},
	"customers":    {"contacts", "places"},
	"messaging":    {"contacts"},
	"sales":        {"contacts", "customers"},
	"ai":           {"tenants", "apps", "identity", "billing"},
	"exports":      {"identity", "tenants", "apps", "webhooks", "billing", "ai", "contacts", "customers", "sales"},
	"webhooks":     producing,
	"connectors":   {"tenants"},
	"records":      {"objects", "tenants", "customers", "contacts", "sales", "fieldservice"},
	"routing":      {"fieldservice", "scheduling"},
	"agreements":   {"customers", "catalog", "fieldservice"},
	"fieldservice": {"customers", "catalog", "scheduling", "objects", "records", "tenants"},
	"payments":     {"customers"},
	"invoicing":    {"customers", "catalog", "payments", "fieldservice", "agreements"},
	"tasks":        {"tenants", "customers", "contacts", "sales", "fieldservice", "records"},
	"activity":     {"tenants", "tasks", "customers", "contacts", "sales", "fieldservice", "records"},
	"files":        {"objects", "records"},
	"documents":    {"files"},
	"workflows":    producing,
	"quotes":       {"customers", "contacts", "catalog", "agreements", "fieldservice", "apps", "tenants", "documents"},
	"reporting":    {"agreements", "fieldservice", "routing", "applicationrecords", "identity", "scheduling"},
	"search":       {"objects"},
}

func (p platform) services() []service.Service {
	return []service.Service{p.identity, p.tenants, p.webhooks, p.apps, p.billing, p.ai, p.connectors, p.contacts,
		p.customers, p.messaging, p.sales, p.exports, p.agreements, p.objects, p.records, p.applicationRecords, p.routing,
		p.catalog, p.scheduling, p.fieldservice, p.files, p.tasks, p.activity, p.places, p.payments,
		p.invoicing, p.workflows, p.reporting, p.quotes, p.documents, p.search}
}

// hosts is everything the API serves operations from: its services, and the platform's own (the security log's
// reader), which has a service's shape but is no service: its migrations are the platform's (sources).
func (p platform) hosts() []service.Service { return append(p.services(), p.log) }

// people is how the security log names who acted and whom it was done to (securitylog.People): the identity client.
// reportingNames names the technicians reporting groups by: members through identity, resources through scheduling.
func reportingNames(people *identityclient.Client, resources *schedulingclient.Client) reporting.Names {
	return reporting.Names{
		People: func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
			found, err := people.People(ctx, ids)
			out := make(map[uuid.UUID]string, len(found))
			for id, person := range found {
				if person.Name != nil && *person.Name != "" {
					out[id] = *person.Name
				} else {
					out[id] = person.Email
				}
			}
			return out, err
		},
		Resources: func(ctx context.Context, ids []typeid.ResourceID) (map[typeid.ResourceID]string, error) {
			found, err := resources.Resources(ctx, ids)
			out := make(map[typeid.ResourceID]string, len(found))
			for id, r := range found {
				out[id] = r.Name
			}
			return out, err
		},
	}
}

type people struct{ identity *identityclient.Client }

func (p people) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]securitylog.Person, error) {
	found, err := p.identity.People(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]securitylog.Person, len(found))
	for id, person := range found {
		out[id] = securitylog.Person{Name: person.Name, Email: person.Email, AvatarURL: person.AvatarURL}
	}
	return out, nil
}

// hosting is the services of names, in services()'s order.
func (p platform) hosting(names []string) []service.Service {
	var out []service.Service
	for _, svc := range p.services() {
		if slices.Contains(names, svc.Name()) {
			out = append(out, svc)
		}
	}
	return out
}

// edge wires the services that answer the edge's questions into it, each through its client: who a credential is,
// and whether its user is in a workspace; and where each service another process runs is, to forward its operations
// to. The platform never imports a service; this is where they meet.
func (p platform) edge() server.Edge {
	remotes := map[string]server.Remote{}
	for name, origin := range p.remote {
		remotes[name] = server.Remote{Origin: origin, Signer: p.keys.Signer}
	}
	return server.Edge{Credentials: credentials{identity: p.identityClient, apps: p.appsClient,
		tenants: p.tenantsClient},
		Workspaces: p.tenantsClient, SignOns: p.identityClient, Apps: p.appsClient, Limits: p.limits, Usage: p.usage,
		Remotes: remotes, Gate: p.gate, Confirmations: p.identityClient, Reach: p.reach}
}

// reach is what's on where an MCP token reaches (mcp.Reach), for tools/list: the workspaces its person is in that its
// grant reaches, as tenants says, and in them, as apps says, the apps on and the tools installed apps add.
func (p platform) reach(ctx context.Context, pr auth.Principal) (mcp.Reached, error) {
	in, err := p.tenantsClient.UserWorkspaces(ctx, pr.User)
	if err != nil {
		return mcp.Reached{}, err
	}
	reached := slices.DeleteFunc(in, func(ws uuid.UUID) bool { return !pr.InWorkspace(ws) })
	if len(reached) == 0 {
		return mcp.Reached{}, nil
	}
	r, err := p.appsClient.ToolReach(ctx, reached)
	if err != nil {
		return mcp.Reached{}, err
	}
	out := mcp.Reached{Apps: r.Apps}
	for _, t := range r.Tools {
		out.Tools = append(out.Tools, mcp.AppTool{App: t.App, AppName: t.AppName, Name: t.Name,
			Description: t.Description, InputSchema: t.InputSchema, Scopes: t.Scopes})
	}
	return out, nil
}

// teller is apps' way to email a person, and to say who people are (apps.Teller): the identity client. Everything apps
// tells a person is about who can reach their account, so it's security mail: always sent, to their primary address.
type teller struct{ identity *identityclient.Client }

func (t teller) Tell(ctx context.Context, user uuid.UUID, m mail.Message) error {
	return t.identity.Tell(ctx, identityclient.Message{User: typeid.UserID(user), Category: identityclient.CategorySecurity,
		Subject: m.Subject, Text: m.Text, HTML: m.HTML})
}

func (t teller) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]apps.Person, error) {
	people, err := t.identity.People(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]apps.Person, len(people))
	for id, p := range people {
		out[id] = apps.Person{Name: p.Name, Email: p.Email, AvatarURL: p.AvatarURL}
	}
	return out, nil
}

// credentials routes a secret to the service that issued it, by its prefix: an OAuth access token (hba_) or an
// installation token (hbi_) to apps, a workspace access token (hbw_) to tenants, each through its client; anything
// else, a session's token or a personal access token, to identity.
type credentials struct{ identity, apps, tenants auth.Credentials }

func (c credentials) Authenticate(ctx context.Context, secret string) (auth.Principal, error) {
	switch {
	case strings.HasPrefix(secret, credential.AccessTokenPrefix),
		strings.HasPrefix(secret, credential.InstallationTokenPrefix):
		return c.apps.Authenticate(ctx, secret)
	case strings.HasPrefix(secret, credential.WorkspaceTokenPrefix):
		return c.tenants.Authenticate(ctx, secret)
	}
	return c.identity.Authenticate(ctx, secret)
}

// connect is p with its clients pointed at the services in.URLs names, in the processes there, with service tokens
// its keys sign; the rest stay in process. The edge forwards those services' operations there too (edge).
func (p platform) connect(in config.Internal) platform {
	p.remote = map[string]string{}
	maps.Copy(p.remote, in.URLs)
	p.parts = maps.Clone(p.parts)
	for _, name := range exportParts {
		if u := in.URLs[name]; u != "" {
			p.parts[name] = rpc.Remote(name, u, p.keys.Signer)
		}
	}
	if in.URLs["apps"] != "" {
		p.appsClient = appsclient.New(p.parts["apps"])
	}
	if in.URLs["tenants"] != "" {
		p.tenantsClient = tenantsclient.New(p.parts["tenants"])
	}
	if u := in.URLs["identity"]; u != "" {
		p.identityClient = identityclient.New(rpc.Remote("identity", u, p.keys.Signer))
	}
	if in.URLs["billing"] != "" {
		p.billingClient = billingclient.New(p.parts["billing"])
	}
	if in.URLs["ai"] != "" {
		p.aiClient = aiclient.New(p.parts["ai"])
	}
	if in.URLs["contacts"] != "" {
		p.contactsClient = contactsclient.New(p.parts["contacts"])
	}
	if in.URLs["customers"] != "" {
		p.customersClient = customersclient.New(p.parts["customers"])
	}
	if u := in.URLs["places"]; u != "" {
		p.placesClient = placesclient.New(rpc.Remote("places", u, p.keys.Signer))
	}
	if u := in.URLs["objects"]; u != "" {
		p.objectsClient = objectsclient.New(rpc.Remote("objects", u, p.keys.Signer))
	}
	if u := in.URLs["records"]; u != "" {
		p.recordsClient = recordsclient.New(rpc.Remote("records", u, p.keys.Signer))
	}
	if u := in.URLs["fieldservice"]; u != "" {
		p.fieldserviceClient = fieldserviceclient.New(rpc.Remote("fieldservice", u, p.keys.Signer))
	}
	if u := in.URLs["agreements"]; u != "" {
		p.agreementsClient = agreementsclient.New(rpc.Remote("agreements", u, p.keys.Signer))
	}
	if u := in.URLs["catalog"]; u != "" {
		p.catalogClient = catalogclient.New(rpc.Remote("catalog", u, p.keys.Signer))
	}
	if u := in.URLs["scheduling"]; u != "" {
		p.schedulingClient = schedulingclient.New(rpc.Remote("scheduling", u, p.keys.Signer))
	}
	if u := in.URLs["payments"]; u != "" {
		p.paymentsClient = paymentsclient.New(rpc.Remote("payments", u, p.keys.Signer))
	}
	if u := in.URLs["invoicing"]; u != "" {
		p.invoicingClient = invoicingclient.New(rpc.Remote("invoicing", u, p.keys.Signer))
	}
	if in.URLs["sales"] != "" {
		p.salesClient = salesclient.New(p.parts["sales"])
	}
	if u := in.URLs["tasks"]; u != "" {
		p.tasksClient = tasksclient.New(rpc.Remote("tasks", u, p.keys.Signer))
	}
	if u := in.URLs["files"]; u != "" {
		p.filesClient = filesclient.New(rpc.Remote("files", u, p.keys.Signer))
	}
	if u := in.URLs["quotes"]; u != "" {
		p.quotesClient = quotesclient.New(rpc.Remote("quotes", u, p.keys.Signer))
	}
	if u := in.URLs[documents.Name]; u != "" {
		p.documentsClient = documentsclient.New(rpc.Remote(documents.Name, u, p.keys.Signer))
	}
	if u := in.URLs["messaging"]; u != "" {
		p.messagingClient = messagingclient.New(rpc.Remote("messaging", u, p.keys.Signer))
	}
	if u := in.URLs["routing"]; u != "" {
		p.routingClient = routingclient.New(rpc.Remote("routing", u, p.keys.Signer))
	}
	if u := in.URLs[applicationrecords.Name]; u != "" {
		p.applicationRecordsClient = applicationrecordsclient.New(rpc.Remote(applicationrecords.Name, u,
			p.keys.Signer))
	}
	if u := in.URLs[activity.Name]; u != "" {
		p.activityClient = activityclient.New(rpc.Remote(activity.Name, u, p.keys.Signer))
	}
	p.wire()
	return p
}

// internal is the internal handler of each of names that has one, by name: what the internal listener serves to
// other processes (server.NewInternal).
func (p platform) internal(names []string) map[string]http.Handler {
	all := map[string]http.Handler{"apps": p.apps.Internal(), "identity": p.identity.Internal(),
		"tenants": p.tenants.Internal(), "billing": p.billing.Internal(), "contacts": p.contacts.Internal(),
		"customers": p.customers.Internal(), "webhooks": p.webhooks.Internal(), "ai": p.ai.Internal(),
		"sales": p.sales.Internal(), "objects": p.objects.Internal(), "records": p.records.Internal(),
		"connectors": p.connectors.Internal(), "agreements": p.agreements.Internal(), "catalog": p.catalog.Internal(),
		"scheduling": p.scheduling.Internal(), "fieldservice": p.fieldservice.Internal(), "files": p.files.Internal(),
		"tasks": p.tasks.Internal(), "activity": p.activity.Internal(), "messaging": p.messaging.Internal(),
		"routing": p.routing.Internal(), applicationrecords.Name: p.applicationRecords.Internal(),
		"places": p.places.Internal(), "quotes": p.quotes.Internal(), "payments": p.payments.Internal(),
		"invoicing": p.invoicing.Internal(), documents.Name: p.documents.Internal()}
	out := map[string]http.Handler{}
	for _, name := range names {
		if h, ok := all[name]; ok {
			out[name] = h
		}
	}
	return out
}

// run serves what sel runs until ctx is done or a listener fails: the API on cfg's address, and, when in.Port is
// set, the internal listener on its own, with the hosted services' internal endpoints and, in a process without the
// API, their public operations, for the API to forward to. A request's panic, or its 5xx's cause, is reported to
// tracker (nil: nowhere).
func run(ctx context.Context, log *slog.Logger, cfg config.Config, sel config.Selection, in config.Internal,
	p platform, tracker *errortracking.Tracker) error {
	if _, err := registerEvents(p.hosting(sel.Services)); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type listener struct {
		addr string
		h    server.Drainer
	}
	var listeners []listener
	if sel.API {
		// New builds the handler, and each request it serves brings its own context.
		h := server.New(log, cfg, p.edge(), p.hosts()...).ReportTo(tracker) //nolint:contextcheck // not a request's
		// The assistant acts through the API's own operations, as the person asking: this handler's, edge and all.
		p.ai.WithActions(h)
		// Workflows act through them too, as themselves: the same edge, each held to its owner's role.
		p.workflows.WithDispatcher(h)
		// A saved view's records are its object's own list, run through them as the person opening the view.
		p.search.WithLists(h)
		listeners = append(listeners, listener{cfg.Addr(), h})
	}
	if in.Port != "" {
		var public http.Handler
		if !sel.API {
			public = server.NewService(log, cfg, p.hosting(sel.Services)...).ReportTo(tracker) //nolint:contextcheck // as New
		}
		h := server.NewInternal(p.keys.Verifier, p.internal(sel.Services), public, sel.Services)
		listeners = append(listeners, listener{net.JoinHostPort(cfg.Host, in.Port), h})
	}
	// The hosted services' background work, on every machine running them: each service's job runner over its own
	// queue. Each stops claiming once ctx ends, and drains what's running beside the listeners' own draining.
	var background sync.WaitGroup
	for _, svc := range p.hosting(sel.Services) {
		if b, ok := svc.(service.Background); ok {
			background.Go(func() {
				if err := b.Background(ctx); err != nil {
					log.ErrorContext(ctx, "a service's background work stopped", "service", svc.Name(),
						"error", err.Error())
				}
			})
		}
	}
	// The hosted services' event followers (internal/events), each subscription's partitions on whichever machine
	// holds their leases, and a listener on each database's direct connection, waking the reads waiting on the logs
	// there as any machine's relay commits.
	logs := map[string][]*events.Log{}
	for _, svc := range p.hosting(sel.Services) {
		if pr, ok := svc.(service.Producer); ok {
			pool := ""
			if own := p.pools[svc.Name()]; own != nil && own != p.pools[""] {
				pool = svc.Name()
			}
			logs[pool] = append(logs[pool], pr.EventLog())
		}
		if c, ok := svc.(service.Consumer); ok {
			background.Go(func() { _ = c.EventFollower().Run(ctx) })
		}
	}
	for pool, ls := range logs {
		if u := p.direct[pool]; u != "" {
			background.Go(func() { events.Listen(ctx, u, ls...) })
		}
	}
	// Each hosted service's purge of deleted workspaces, following tenants' workspace.deleted in its schema.
	for _, name := range purged(p.hosting(sel.Services)) {
		pr := purge.New(p.pools.of(name), name, p.tenantsClient.Events(), tenantsclient.WorkspaceDeleted.Declared(),
			p.tenantsClient.ConfirmPurge)
		background.Go(func() {
			if err := pr.Run(ctx); err != nil {
				log.ErrorContext(ctx, "a service's purges stopped", "service", name, "error", err.Error())
			}
		})
	}
	if sel.API {
		// The edge's count of requests, recorded every few seconds, and once more as the process stops.
		background.Go(func() { p.usage.Run(ctx, metering.Every) })
	}
	defer background.Wait()
	errs := make(chan error, len(listeners))
	for _, l := range listeners {
		go func() {
			errs <- server.Run(ctx, log, l.addr, l.h)
			cancel()
		}()
	}
	var err error
	for range listeners {
		if e := <-errs; err == nil {
			err = e
		}
	}
	return err
}

// hosted are the services the API runs, without a database: for what only needs their names and migrations.
func hosted() []service.Service { return newPlatform(nil, nil, identity.PwnedPasswords{}).services() }

// names are the hosted services' names, as SERVICES and the <NAME>_ settings name them.
func names() []string {
	var out []string
	for _, svc := range hosted() {
		out = append(out, svc.Name())
	}
	return out
}

// sources are the migrations `harbinger migrate` applies to one database: the platform's own (the rate limit's counts
// and the security log), then each hosted service's, with every service in it.
func sources() []migrate.Source {
	srcs := []migrate.Source{ratelimit.Source(), securitylog.Source()}
	for _, svc := range hosted() {
		srcs = append(srcs, serviceSource(svc)...)
	}
	return srcs
}

// serviceSource is a service's migrations, after the platform components it keeps in its schema (its job queue), and
// those its workspaces' purge needs (internal/purge), which every service with a schema keeps.
func serviceSource(svc service.Service) []migrate.Source {
	var srcs []migrate.Source
	if c, ok := svc.(service.Components); ok {
		srcs = append(srcs, c.Components()...)
	}
	if m := svc.Migrations(); m != nil {
		srcs = append(srcs, purge.Components(svc.Name(), srcs)...)
		srcs = append(srcs, migrate.Source{Schema: svc.Name(), FS: m})
	}
	return srcs
}

// purged are the services whose schemas a deleted workspace is purged from: every one with a schema.
func purged(svcs []service.Service) []string {
	var out []string
	for _, svc := range svcs {
		if svc.Migrations() != nil {
			out = append(out, svc.Name())
		}
	}
	return out
}

// target is one database `harbinger migrate` applies migrations to, as its owner: the setting naming it, its
// connection (a secret), and what goes in it.
type target struct {
	setting, url string
	sources      []migrate.Source
	// publishers are its services with data of their own the binary carries (service.Publisher), written once its
	// migrations are.
	publishers []service.Publisher
}

// targets are the databases to migrate: the shared one (DATABASE_OWNER_URL), with the platform's own schemas and every
// service without a database of its own; and each service's own (<NAME>_DATABASE_OWNER_URL), with its schema and the
// platform's, since what a service's operations write through internal/securitylog and the rest lands in its own
// database, inside its own transaction.
func targets(getenv func(string) string, env config.Env) ([]target, error) {
	ownerURL, err := config.LocalDefault(getenv, env, "DATABASE_OWNER_URL", localOwnerURL)
	if err != nil {
		return nil, err
	}
	shared := target{setting: "DATABASE_OWNER_URL", url: ownerURL,
		sources: []migrate.Source{ratelimit.Source(), securitylog.Source()}}
	var own []target
	for _, svc := range hosted() {
		db, ok, err := config.ServiceDatabase(getenv, svc.Name())
		if err != nil {
			return nil, err
		}
		pub, publishes := svc.(service.Publisher)
		if !ok {
			shared.sources = append(shared.sources, serviceSource(svc)...)
			if publishes {
				shared.publishers = append(shared.publishers, pub)
			}
			continue
		}
		t := target{setting: config.ServiceSetting(svc.Name(), "DATABASE_OWNER_URL"), url: db.OwnerURL,
			sources: append([]migrate.Source{ratelimit.Source(), securitylog.Source()}, serviceSource(svc)...)}
		if publishes {
			t.publishers = append(t.publishers, pub)
		}
		own = append(own, t)
	}
	return append([]target{shared}, own...), nil
}

// openPools opens, as the app role, a pool for each of names with a database of its own (<NAME>_DATABASE_URL), and
// the shared one (DATABASE_URL) when shared is true or any of them has none. Every setting is read before anything
// connects. open is database.Open, or for a server database.OpenWarm.
func openPools(ctx context.Context, getenv func(string) string, env config.Env, names []string, shared bool,
	open func(context.Context, string) (*pgxpool.Pool, error)) (pools, error) {
	urls := map[string]string{}
	for _, name := range names {
		db, ok, err := config.ServiceDatabase(getenv, name)
		if err != nil {
			return nil, err
		}
		if ok {
			urls[name] = db.URL
		} else {
			shared = true
		}
	}
	if shared {
		u, err := config.LocalDefault(getenv, env, "DATABASE_URL", localDatabaseURL)
		if err != nil {
			return nil, err
		}
		urls[""] = u
	}
	ps := pools{}
	for name, u := range urls {
		// As the app role, under row-level security: Open refuses a role that would see every tenant's rows.
		pool, err := open(ctx, u)
		if err != nil {
			ps.close()
			return nil, err
		}
		ps[name] = pool
	}
	return ps, nil
}

// registerEvents registers every type of event the hosted services record, refusing what isn't sound: a type
// declared twice, outside its producer's namespaces, or public without a scope in the catalog.
func registerEvents(svcs []service.Service) (*events.Registry, error) {
	r := events.NewRegistry()
	for _, svc := range svcs {
		if p, ok := svc.(service.Producer); ok {
			if err := r.Register(svc.Name(), p.EventNamespaces(), p.EventLog().Types()...); err != nil {
				return nil, fmt.Errorf("registering %s's events: %w", svc.Name(), err)
			}
		}
	}
	return r, nil
}

// directs are the app role's connections straight to Postgres, by pool as pools names them, for what needs a session
// of its own and nothing else: LISTEN, which a pooler in transaction mode would drop between transactions
// (docs/engineering/events.md#behind-a-transaction-mode-pooler). Secrets, never printed.
type directs map[string]string

// loadDirects reads, for each of names with a database of its own, <NAME>_DATABASE_DIRECT_URL, and for the shared
// database, when any of them has none, DATABASE_DIRECT_URL. Each is required outside local, and none
// may name the pooler's host: a LISTEN there would stop hearing without a word. Locally the shared one defaults to
// compose.yml's Postgres, and a service's own may be left unset, its events then heard by polling alone, within a
// second.
func loadDirects(getenv func(string) string, env config.Env, names []string) (directs, error) {
	shared := false
	settings := map[string]string{}
	for _, name := range names {
		_, ok, err := config.ServiceDatabase(getenv, name)
		if err != nil {
			return nil, err
		}
		if ok {
			settings[name] = config.ServiceSetting(name, "DATABASE_DIRECT_URL")
		} else {
			shared = true
		}
	}
	if shared {
		settings[""] = "DATABASE_DIRECT_URL"
	}
	out := directs{}
	for pool, setting := range settings {
		local := ""
		if pool == "" {
			local = localDirectURL
		}
		u, err := config.LocalDefault(getenv, env, setting, local)
		if err != nil {
			return nil, err
		}
		if u == "" {
			continue
		}
		if kind := database.HostKind(u); kind == database.HostPooled || kind == database.HostUnknown {
			return nil, fmt.Errorf("%s is %s: it takes the app role's connection straight to Postgres (the "+
				"direct host), never the pooler's", setting, map[string]string{
				database.HostPooled: "on the connection pooler's host", database.HostUnknown: "not a Postgres URL"}[kind])
		}
		out[pool] = u
	}
	return out, nil
}

// kinds is the kind of host each direct connection names, by its setting, never the URL: for the hosting log line.
func (d directs) kinds() map[string]string {
	out := map[string]string{}
	for pool, u := range d {
		setting := "DATABASE_DIRECT_URL"
		if pool != "" {
			setting = config.ServiceSetting(pool, "DATABASE_DIRECT_URL")
		}
		out[setting] = database.HostKind(u)
	}
	return out
}

// hostKinds is the kind of host each pool's URL names (pooled, direct, local or other), never the URL: for the
// hosting log line.
func hostKinds(getenv func(string) string, ps pools, env config.Env) map[string]string {
	kinds := map[string]string{}
	for name, pool := range ps {
		if pool == nil {
			continue
		}
		setting := "DATABASE_URL"
		if name != "" {
			setting = config.ServiceSetting(name, "DATABASE_URL")
		}
		u := getenv(setting)
		if u == "" && env == config.EnvLocal {
			u = localDatabaseURL
		}
		kinds[setting] = database.HostKind(u)
	}
	return kinds
}

// localDatabaseURL is compose.yml's database as the app role, through its pooler (PgBouncer, in transaction mode), as
// the API connects hosted.
const localDatabaseURL = "postgres://harbinger_app:harbinger_app@127.0.0.1:6432/harbinger"

// localOwnerURL is compose.yml's database as the owner, straight to Postgres, as migrations connect hosted.
const localOwnerURL = "postgres://harbinger_owner:harbinger_owner@127.0.0.1:5432/harbinger"

// localDirectURL is compose.yml's database as the app role, straight to Postgres, past its pooler: where LISTEN goes.
const localDirectURL = "postgres://harbinger_app:harbinger_app@127.0.0.1:5432/harbinger"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if err := command(cmd); err != nil {
		fmt.Fprintln(os.Stderr, "harbinger:", err)
		os.Exit(1)
	}
}

// command runs cmd until it's done or the process is told to stop (SIGINT, SIGTERM).
func command(cmd string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var args []string
	if len(os.Args) > 2 {
		args = os.Args[2:]
	}
	switch cmd {
	case "serve":
		return serve(ctx, os.Getenv, args, slog.SetDefault)
	case "migrate":
		return runMigrate(ctx, os.Getenv)
	case "seed":
		return runSeed(ctx, os.Getenv, os.Args[2:])
	case "release":
		return release(ctx, os.Getenv)
	case "emails":
		return runEmails(os.Args[2:])
	case "database-hosts":
		databaseHosts(os.Stdout, os.Getenv)
		return nil
	case "import-client-document":
		return importClientDocument(ctx, os.Getenv, os.Args[2:], os.Stdin, os.Stdout)
	case "billing":
		return runBilling(ctx, os.Getenv, os.Args[2:], os.Stdout)
	case "complimentary":
		return runComplimentary(ctx, os.Getenv, os.Args[2:], os.Stdout)
	case "operators":
		return runOperators(ctx, os.Getenv, os.Args[2:], os.Stdout)
	case "listings":
		return runListings(ctx, os.Getenv, args, os.Stdout)
	case "service-token-key":
		return serviceTokenKey(args, os.Stdout)
	case "reseal":
		return runReseal(ctx, os.Getenv, args, os.Stdout)
	case "healthcheck":
		return runHealthcheck(ctx, os.Getenv, args)
	case "routing":
		return runRouting(ctx, os.Getenv, args, os.Stdout)
	case "map-tiles":
		return runMapTiles(ctx, os.Getenv, args, os.Stdout)
	default:
		return fmt.Errorf("unknown command %q: serve, migrate, seed, release, emails, database-hosts, billing, complimentary, "+
			"listings, operators, import-client-document, service-token-key, reseal, healthcheck, routing or map-tiles", cmd)
	}
}

// logger writes JSON on stdout, one line each, every line naming the environment and the build, and a request's
// lines its request_id.
func logger(cfg config.Config) *slog.Logger {
	return slog.New(server.LogHandler(slog.NewJSONHandler(os.Stdout, nil))).
		With("env", string(cfg.Env), "version", cfg.Version)
}

// runSeed makes the seeded accounts and apps (internal/seed) in this environment's database, as the app role, under
// row-level security like any request: --reset (the default) puts each back as written, signing it out; --missing
// makes only what doesn't exist yet. Either way, it makes the real people SEED_WORKSPACE_OWNERS names owners of
// Harbinger's workspace and of the demo's: with SEED_WORKSPACE_OWNER_PASSWORD, as seeded accounts with that password
// (seed.OwnerAccounts), so a database reset from nothing has them again; without it, their own accounts, or an
// invitation for those who have none yet (seed.Owners). It logs how many, never who. And it installs Harbinger's own
// apps on the seeded workspaces seed.Installs names, as their owners would.
//
// The seeds, in order, each a plain name and what it's for:
//
//   - accounts: the seeded people to sign in as, one for each situation worth trying (seed.Accounts), and their
//     workspaces.
//   - owners: the Harbinger workspace's and the demo's real owners, the people SEED_WORKSPACE_OWNERS names: seeded
//     accounts among the rest with SEED_WORKSPACE_OWNER_PASSWORD, else found or invited here.
//   - apps: Harbinger's own app and a developer's, installed and asked for (seed.Apps).
//   - installs: Harbinger's own apps on the seeded workspaces that have them (seed.Installs), installed as their
//     owners would: Pipeline on Northwind, on Harbinger's own and on the demo, and Field service and Quotes on the
//     demo.
//   - harbinger: Harbinger's own workspace as a working software company has it (seed.HarbingerCustomers, its
//     catalog, pipeline and deals): businesses at their offices, what it sells, and deals at every stage.
//   - demo: a sample recurring home-services company, for walkthroughs (seed.Demo): its made-up people here, its
//     records from each app's own seeder after.
//   - demo catalog: what the demo sells, five services and three products in US dollars (seed.DemoItems).
//   - demo schedule: the demo's four technicians, bookable weekdays 8:00 to 17:00 (seed.DemoResources), and their
//     jobs' visits.
//   - demo jobs: a week of jobs around the day it's seeded (seed.DemoJobs), done, under way and scheduled, three a day
//     for each technician, and six new ones for the dispatch board.
//   - demo photos: what the technicians photographed on the last working day's visits (seed.DemoPhotos), drawn by the
//     seed, kept in the private bucket and attached to their jobs: none where files are off, with no bucket.
//   - demo customers: the demo's sixty customers (seed.DemoCustomers), the people holding them, and their places on
//     the map, at the fixed IDs the apps serving them name: Contacts seeds the people, then Customers the rest.
//   - demo deals: the demo's sales pipeline and a dozen deals across its stages, with those customers (seed.DemoDeals).
//   - demo messaging: the demo's email address and number (seed.DemoSenders), its templates: a visit's reminder,
//     the technician on the way, the service report and a seasonal offer (seed.DemoTemplates), and what it sent:
//     the last working day's service reports and today's reminders, delivered, one bounced and one undeliverable
//     (seed.DemoMessages).
//   - demo quotes: three quotes (seed.DemoQuotes): one accepted and signed, which made its quarterly maintenance
//     agreement through Agreements, one sent and waiting, and one draft.
//   - demo agreements: fifty service agreements, one a customer, at a mix of frequencies and prices, most active, four
//     paused and two cancelled (seed.DemoAgreements), their visits ahead made, and the next four weeks' as jobs.
//   - demo routes: three territories from the depot (seed.DemoTerritories), and an applied route plan for each day of
//     the jobs' visits, from the last working day to three ahead (seed.DemoRoutePlans).
//   - demo billing: the test payment provider, where it's offered (seed.DemoPaymentAccount); Delaware's rate of no
//     sales tax (seed.DemoTaxRate); and invoices (seed.DemoInvoices): two months of them, paid, one in part and two
//     overdue, and the last working day's done jobs billed.
//   - demo tasks: the office's and the technicians' to-dos, on customers and jobs, two done (seed.DemoTasks).
//   - demo workflows: five, owned by the office manager, each making a task when something needs a person: a text or
//     an email that didn't arrive, consent withdrawn, a job's task done, a member joined (seed.DemoWorkflows).
//
// It refuses production, and any environment it doesn't know, before reading anything else or connecting to anything.
func runSeed(ctx context.Context, getenv func(string) string, args []string) error {
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	missing := flags.Bool("missing", false, "make only what doesn't exist yet, signing nobody out")
	reset := flags.Bool("reset", false, "put every seeded account back as written, signing it out (the default)")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		return errors.New("usage: harbinger seed [--reset | --missing]")
	}
	if *missing && *reset {
		return errors.New("seed --reset or --missing, not both")
	}
	mode := seed.Reset
	if *missing {
		mode = seed.Missing
	}
	env, err := config.LoadEnv(getenv)
	if err != nil {
		return err
	}
	if !seed.Allowed(env) {
		return fmt.Errorf("seeding is never done in %s: only local, test and staging have seeded accounts", env)
	}
	emails, err := seed.LoadOwners(getenv, env)
	if err != nil {
		return err
	}
	// With a password for them, the real owners are seeded accounts like any other, owners where the seed says, and
	// nobody is left to invite.
	ownerAccounts, err := seed.OwnerAccounts(getenv, env)
	if err != nil {
		return err
	}
	if len(ownerAccounts) > 0 {
		emails = nil
	}
	everyone := append(seed.Everyone(), ownerAccounts...)
	ps, err := openPools(ctx, getenv, env, names(), true, database.Open)
	if err != nil {
		return err
	}
	defer ps.close()
	p := newPlatformOn(ps, nil, identity.PwnedPasswords{}, servicetoken.Ephemeral())
	version := getenv("VERSION")
	if version == "" {
		version = "dev"
	}
	log := logger(config.Config{Env: env, Version: version})
	// The demo's photos go in the private bucket files keep their bytes in, where this install has one.
	filesBucket, _, err := loadFiles(ctx, log, getenv, env)
	if err != nil {
		return err
	}
	p.files.WithBucket(filesBucket)
	// The demo's payment provider is the test provider, where this install offers it: its webhook's secret is sealed
	// with the install's keys (ENCRYPTION_KEY), which the API opens it with.
	paying, err := config.LoadPayments(getenv, env)
	if err != nil {
		return err
	}
	if paying.TestProvider {
		secrets, err := secretbox.FromEnv(getenv, env)
		if err != nil {
			return err
		}
		p.payments.WithSecrets(secrets).WithTestProvider(true)
	}
	owners := p.tenants.Seeder(seed.HarbingerOwners(emails), seed.DemoOwners(emails))
	// The demo's jobs, around today: the same for Scheduling's visits, Field service's jobs, and the route plans,
	// invoices, messages and tasks about them.
	now := time.Now()
	jobs := func() []seed.Job { return seed.DemoJobs(now) }
	if err := seed.Run(ctx, env, mode, everyone, p.identity, owners, p.apps.Seeder(seed.Apps),
		p.apps.Installs(seed.Installs), p.objects.Seeder(),
		p.contacts.Seeder(seed.Harbinger, seed.HarbingerCustomers),
		p.customers.Seeder(seed.Harbinger, seed.HarbingerCustomers),
		p.sales.Seeder(seed.Harbinger, seed.HarbingerPipeline, seed.HarbingerDeals, seed.HarbingerSalesLead.ID),
		p.catalog.Seeder(seed.Harbinger, seed.HarbingerItems),
		p.contacts.Seeder(seed.Demo, seed.DemoCustomers),
		p.customers.Seeder(seed.Demo, seed.DemoCustomers),
		p.sales.Seeder(seed.Demo, seed.DemoPipeline, seed.DemoDeals, seed.DemoOfficeManager.ID),
		p.catalog.Seeder(seed.Demo, seed.DemoItems, seed.DemoRegulatedItems...),
		p.scheduling.Seeder(seed.Demo, seed.DemoResources, jobs),
		p.fieldservice.Seeder(seed.Demo, seed.DemoResources, jobs),
		p.files.Seeder(seed.Demo, func() []seed.Photo { return seed.DemoPhotos(jobs()) }),
		p.applicationRecords.Seeder(seed.Demo, seed.DemoJurisdictions,
			func() []seed.Application { return seed.DemoApplications(jobs()) }),
		p.messaging.Seeder(seed.Demo, seed.DemoSenders, seed.DemoTemplates,
			func() []seed.Message { return seed.DemoMessages(now, jobs()) }),
		p.quotes.Seeder(seed.Demo, func() []seed.Quote { return seed.DemoQuotes(now) }),
		p.agreements.Seeder(seed.Demo, func() []seed.Agreement { return seed.DemoAgreements(now) }),
		p.routing.Seeder(seed.Demo, seed.DemoTerritories, func() []seed.RoutePlan {
			return seed.DemoRoutePlans(jobs())
		}),
		p.payments.Seeder(seed.Demo, seed.DemoPaymentAccount),
		p.invoicing.Seeder(seed.Demo, seed.DemoTaxRate, func() []seed.Invoice {
			return seed.DemoInvoices(now, jobs())
		}),
		p.tasks.Seeder(seed.Demo, func() []seed.Task { return seed.DemoTasks(now, jobs()) }),
		p.workflows.Seeder(seed.Demo, seed.DemoWorkflows)); err != nil {
		return err
	}
	if err := p.catchUpReports(ctx); err != nil {
		return err
	}
	log.InfoContext(ctx, "seeded", "mode", string(mode), "accounts", len(everyone), "apps", len(seed.Apps),
		"owners", owners.Owners+len(ownerAccounts), "owners_invited", owners.Invited)
	return nil
}

// catchUpReports relays what the seed recorded in the producers' logs and brings reporting's read models up to them,
// so the seeded workspaces' dashboards count what was just seeded rather than waiting for a server's follower.
func (p platform) catchUpReports(ctx context.Context) error {
	for _, l := range []*events.Log{p.agreements.EventLog(), p.fieldservice.EventLog(), p.routing.EventLog(),
		p.applicationRecords.EventLog()} {
		if err := l.Settle(ctx); err != nil {
			return fmt.Errorf("relaying %s's events: %w", l.Name(), err)
		}
	}
	return p.reporting.CatchUp(ctx)
}

// release is staging's release command, run before a deploy's new code starts: migrate, then seed whatever seeded
// account is missing, signing nobody out. Fly's release command is one command, with no shell to chain two, hence
// this one. Where seeded accounts never belong (production), it only migrates; production's release command is
// migrate anyway. A seeding that fails is logged and doesn't stop the release: the migrations the new code needs
// are applied, and test accounts are no reason to keep it from starting.
func release(ctx context.Context, getenv func(string) string) error {
	// A setting the seed alone reads, set where nothing is seeded, or set wrong, stops the release before anything
	// changes: it would stop the API starting anyway.
	if env, err := config.LoadEnv(getenv); err != nil {
		return err
	} else if _, err := seed.OwnerAccounts(getenv, env); err != nil {
		return err
	}
	if err := runMigrate(ctx, getenv); err != nil {
		return err
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	if !seed.Allowed(cfg.Env) {
		return nil
	}
	if err := runSeed(ctx, getenv, []string{"--missing"}); err != nil {
		logger(cfg).ErrorContext(ctx, "the seeded accounts weren't seeded", "error", err.Error())
	}
	return nil
}

// serve runs the API, its settings from getenv. It hands its logger to setDefault, which main makes the process's
// (slog.SetDefault), so whatever logs without one of its own logs the same; tests, side by side, leave theirs be.
func serve(ctx context.Context, getenv func(string) string, args []string, setDefault func(*slog.Logger)) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	only := flags.String("services", "", "what this process runs: all, or api and the services or apps, comma-separated")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		return errors.New("usage: harbinger serve [--services=all | api,<service or app>,...]")
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	// Seeding reads SEED_WORKSPACE_OWNERS, not serving; but set where nothing is seeded, or set wrong, it stops the API
	// here, at its start, rather than at a seeding nobody watches.
	if _, err := seed.OwnerAccounts(getenv, cfg.Env); err != nil {
		return err
	}
	// What this process runs, and where everything else does: it must reach each service it doesn't host. An app's
	// slug names its services (byApp).
	selected := *only
	if selected == "" {
		selected = getenv("SERVICES")
	}
	if selected, err = byApp(selected, names()); err != nil {
		return err
	}
	sel, err := config.LoadSelection(getenv, cfg.Env, selected, names())
	if err != nil {
		return err
	}
	in, err := config.LoadInternal(getenv, names())
	if err != nil {
		return err
	}
	if err := config.Topology(sel, in, names(), calls); err != nil {
		return err
	}
	in = in.Elsewhere(sel)
	// The service tokens' keys: a signing key wherever a call leaves the process, the public keys wherever one comes
	// in (internal/servicetoken).
	keys, err := servicetoken.Load(getenv, cfg.Env, servicetoken.Need{Sign: len(in.URLs) > 0, Verify: in.Port != ""})
	if err != nil {
		return err
	}
	// Where the client's address comes from: required outside local, none included.
	if cfg.ClientIP, err = config.LoadClientIP(getenv, cfg.Env); err != nil {
		return err
	}
	// The rest of the install, which the API links to: the app, and the site and the docs, each "none" if there's none.
	if cfg.Sites, err = config.LoadSites(getenv, cfg.Env); err != nil {
		return err
	}
	// Where passkeys are made and used: the install's domain, required outside local, which the app and the console
	// are both under.
	passkeys, err := config.LoadPasskeys(getenv, cfg.Env, cfg.Sites)
	if err != nil {
		return err
	}
	// The operators' console's gate, which the API checks again for every operator operation: required outside
	// local, none included, and a proxy's keys fetched before anything is served, so it fails closed.
	gateConfig, err := config.LoadGate(getenv, cfg.Env)
	if err != nil {
		return err
	}
	gate := sudogate.New(gateConfig, nil)
	if err := gate.Ready(ctx); err != nil {
		return err
	}
	// The origin lock: required outside local and test, as enforce, report or off.
	if cfg.Origin, err = config.LoadOrigin(getenv, cfg.Env); err != nil {
		return err
	}
	// The app forwards people's addresses with the internal token. Locally, both use the same stand-in.
	cfg.InternalToken = in.Token
	if cfg.InternalToken == "" && cfg.Env == config.EnvLocal {
		cfg.InternalToken = config.LocalInternalToken
	}
	// The keys secrets are sealed with at rest (single sign-on's client secrets, webhooks' signing secrets), which the
	// keys signing calls to apps' tools derive from: required outside local wherever the tenants, the webhooks or the apps
	// service runs. Never printed.
	var secrets *secretbox.Keys
	if sel.Hosts("tenants") || sel.Hosts("webhooks") || sel.Hosts("connectors") || sel.Hosts("apps") ||
		sel.Hosts("payments") {
		if secrets, err = secretbox.FromEnv(getenv, cfg.Env); err != nil {
			return err
		}
	}
	// The connectors' OAuth apps, each optional, and the test providers: on locally, never in production.
	connecting, err := config.LoadConnectors(getenv, cfg.Env)
	if err != nil {
		return err
	}
	// Payments: the test provider, on locally and never in production, and where Stripe's API is.
	paying, err := config.LoadPayments(getenv, cfg.Env)
	if err != nil {
		return err
	}
	// Billing: required outside local, none included, so plans are never on or off because nobody said.
	bill, err := config.LoadBilling(getenv, cfg.Env)
	if err != nil {
		return err
	}
	// The assistant's models: required outside local, none included, so it's never on or off because nobody said.
	models, err := config.LoadAI(getenv, cfg.Env)
	if err != nil {
		return err
	}
	// Workspace messaging's providers, by channel: required outside local, none included, so messages are never sent,
	// or not, because nobody said.
	sending, err := config.LoadMessaging(getenv, cfg.Env)
	if err != nil {
		return err
	}
	// The routing engine Routing plans with: required outside local, none included, so plans are never on straight
	// lines because nobody said.
	solver, err := engine.LoadConfig(getenv, cfg.Env)
	if err != nil {
		return err
	}
	// The geocoder Places places addresses with: required outside local, none included, so addresses are never left
	// without points because nobody said.
	geocoder, err := geo.LoadConfig(getenv, cfg.Env)
	if err != nil {
		return err
	}
	// The GeoIP database clients' addresses are placed with, kept as evidence beside them: required outside local, none
	// included, and opened here, so a file that isn't there, or isn't a city database, stops the API.
	geoipConfig, err := geoip.LoadConfig(getenv, cfg.Env)
	if err != nil {
		return err
	}
	geoipDB, err := geoipConfig.Open()
	if err != nil {
		return err
	}
	var locator geoip.Locator
	geoipKind := "none"
	if geoipDB != nil {
		defer func() { _ = geoipDB.Close() }()
		locator, geoipKind = geoipDB, geoipDB.Type()
	}
	// The typesetter documents are rendered with: required outside local, none included, and opened here, so one
	// that isn't there, or is pinned to another version, stops the API rather than setting other bytes.
	typesetConfig, err := typeset.LoadConfig(getenv, cfg.Env)
	if err != nil {
		return err
	}
	typesetter, err := typesetConfig.Open(typesetSlots)
	if err != nil {
		return err
	}
	typesetKind := "none"
	if typesetter != nil {
		typesetKind = typeset.Renderer
	}
	log := logger(cfg)
	setDefault(log)
	// Each role's model, and the fallback, checked against the model registry: one that isn't there, or is retired,
	// stops the API here, naming its setting; a deprecated one warns, with its retirement date.
	routes, err := aiModels(ctx, models)
	if err != nil {
		return err
	}
	sender, err := mail.FromEnv(getenv, cfg.Env)
	if err != nil {
		return err
	}
	// Emails' buttons go to the app; their wordmark and home to the site, or with none, the app. Their footer ends
	// with who makes or runs the install only where it says so.
	layout, err := mail.NewLayout(cfg.Sites, getenv(mail.AttributionSetting))
	if err != nil {
		return err
	}
	pwned, err := pwnedPasswords(getenv, cfg.Env)
	if err != nil {
		return err
	}
	bucket, err := storage.FromEnv(getenv, cfg.Env)
	if errors.Is(err, storage.ErrNotConfigured) {
		// Storage is optional: an install without a bucket runs everything else, and avatars and workspace exports
		// answer 503. Said once, as it starts, and not as an error, since nothing's wrong. Any storage setting given is
		// still checked, failing closed.
		log.InfoContext(ctx, "avatars and workspace exports are off: no bucket is configured (AWS_ACCESS_KEY_ID and "+
			"AWS_SECRET_ACCESS_KEY are not set), so their operations answer 503")
		bucket, err = nil, nil
	}
	if err != nil {
		return err
	}
	filesBucket, scanner, err := loadFiles(ctx, log, getenv, cfg.Env)
	if err != nil {
		return err
	}
	// Error tracking (PostHog): required outside local and test, as a project's key or "off".
	tracker, err := errortracking.FromEnv(getenv, cfg.Env, cfg.Version, log)
	if err != nil {
		return err
	}
	defer func() { _ = tracker.Close() }()
	// Each hosted service's database straight to Postgres, for LISTEN: read, and its host checked, before anything
	// connects.
	direct, err := loadDirects(getenv, cfg.Env, sel.Services)
	if err != nil {
		return err
	}
	// The hosted services' databases, and the shared one where the API's rate limit, or a service without one of its
	// own, needs it. Warm: a few connections stay open however quiet it gets, so a request after a quiet spell never
	// waits for one to open.
	ps, err := openPools(ctx, getenv, cfg.Env, sel.Services, sel.API, database.OpenWarm)
	if err != nil {
		return err
	}
	defer ps.close()
	for _, name := range names() {
		if !sel.Hosts(name) {
			ps[name] = nil // another process's: never queried from here
		}
	}
	p := newPlatformOn(ps, sender, pwned, keys).connect(in)
	p.gate = gate
	p.direct = direct
	// Single sign-on's redirect URI, one for every workspace: the app's /sso/callback.
	redirect := cfg.Sites.AppURL("/sso/callback")
	p.identity.WithAvatars(bucket).WithLayout(layout).WithRedirectURI(redirect)
	if passkeys.On() {
		p.identity.WithPasskeys(passkeys)
	}
	if secrets != nil {
		p.tenants.WithSecrets(secrets)
		p.webhooks.WithSecrets(secrets)
		p.connectors.WithSecrets(secrets)
		p.payments.WithSecrets(secrets)
		p.apps.WithSigner(signing.New(secrets))
	}
	// Each connection proving itself by its own key publishes its public half under the API's own URL, as each
	// workspace's SCIM endpoint is; SAML's service providers are each workspace's under the app's /sso/saml.
	p.tenants.WithRedirectURI(redirect).WithPublicURL(cfg.PublicURL).WithSAMLURL(cfg.Sites.AppURL("/sso/saml"))
	p.apps.WithPublicURL(cfg.PublicURL, cfg.MCPPublicURL, cfg.Sites).WithLayout(layout)
	p.tenants.WithMail(sender).WithLayout(layout).WithBilling(bill.On()).WithWorkspaceMode(cfg.WorkspaceMode)
	p.identity.WithWorkspaceMode(cfg.WorkspaceMode)
	p.billing.WithProvider(provider(bill)).WithSites(cfg.Sites)
	p.quotes.WithSites(cfg.Sites).WithLocator(locator)
	p.ai.WithModels(routes).WithLayout(layout)
	p.messaging.WithTransports(messagingTransports(sending)).WithPublicURL(cfg.PublicURL).
		WithSigning(sending.TwilioAuthToken, sending.ResendWebhookSecret).WithLocator(locator)
	// Workspace exports are built into the same bucket, under exports/: without one, asking for an export answers 503.
	p.exports.WithBucket(bucket).WithLayout(layout)
	// Workspaces' files are kept in a private bucket of their own, never the public one: without it, their uploads
	// and links answer 503.
	p.files.WithBucket(filesBucket).WithScanner(scanner)
	// Without a typesetter, rendering answers that it can't yet, and what waits on a document (an accepted quote's)
	// waits.
	p.documents.WithTypesetter(typesetter)
	// Every provider sends a person back to the app's /connections/callback, which hands the code to the API, and
	// tells the API's public address when a connected calendar changes.
	p.connectors.WithConnectors(connecting).WithTestProviders(connecting.TestProviders).
		WithRedirectURI(cfg.Sites.AppURL("/connections/callback")).WithNotifications(cfg.PublicURL)
	p.routing.WithSolver(solver.Solver(nil), solver.Engine())
	if g := geocoder.Geocoder(nil); g != nil {
		p.places.WithGeocoder(g)
	}
	// Each workspace's payment provider sends its events under the API's public address.
	p.payments.WithStripe(payments.NewStripe(paying.StripeAPIURL)).WithTestProvider(paying.TestProvider).
		WithPublicURL(cfg.PublicURL)
	remote := make([]string, 0, len(in.URLs))
	for name := range in.URLs {
		remote = append(remote, name)
	}
	slices.Sort(remote)
	// The kind of host each pool connects to (pooled, once the cluster has a pooler), never the URL.
	log.InfoContext(ctx, "hosting", "api", sel.API, "services", sel.Services, "remote", remote,
		"database_hosts", hostKinds(getenv, ps, cfg.Env), "direct_hosts", direct.kinds(), "billing", string(bill.Provider),
		"workspace_mode", string(cfg.WorkspaceMode), "ai", string(models.Provider), "geocoder", geocoder.Kind(),
		"geoip", geoipKind, "typesetter", typesetKind)
	return run(ctx, log, cfg, sel, in, p, tracker)
}

// typesetSlots is how many documents a machine sets at once: each is a process of its own, of up to a few hundred MB
// for a long one, and past these a render waits its turn.
const typesetSlots = 2

// loadFiles reads the private bucket workspaces' files are kept in (FILES_*), and what scans them (FILES_SCANNER).
// Without the bucket's credentials, files are off and say so once; with them, every setting is required and checked,
// failing closed, the scanner too: none is a choice an install makes, never a default outside local.
func loadFiles(ctx context.Context, log *slog.Logger, getenv func(string) string,
	env config.Env) (*storage.Bucket, filesservice.Scanner, error) {
	bucket, err := storage.FilesFromEnv(getenv, env)
	if errors.Is(err, storage.ErrFilesNotConfigured) {
		log.InfoContext(ctx, "files are off: no private bucket is configured (FILES_AWS_ACCESS_KEY_ID and "+
			"FILES_AWS_SECRET_ACCESS_KEY are not set), so their uploads and links answer 503")
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	setting, err := config.LocalDefault(getenv, env, "FILES_SCANNER", "none")
	if err != nil {
		return nil, nil, err
	}
	scanner, err := filesservice.ParseScanner(setting)
	if err != nil {
		return nil, nil, err
	}
	return bucket, scanner, nil
}

// runMigrate applies the platform's and the hosted services' migrations. DATABASE_OWNER_URL must be set outside
// local, or the release fails before the new code starts, and must reach Postgres itself: migrating holds a session's
// advisory lock and runs long DDL, which a pooler in transaction mode would spread over server connections shared with
// others. A URL on the pooler's host is refused before anything connects.
func runMigrate(ctx context.Context, getenv func(string) string) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	log := logger(cfg)
	ts, err := targets(getenv, cfg.Env)
	if err != nil {
		return err
	}
	for _, t := range ts { // every one checked before any is touched
		if database.HostKind(t.url) == database.HostPooled {
			return fmt.Errorf("%s is on the connection pooler's host: migrations need the direct one (the install "+
				"guide's Postgres section: web/docs/content/docs/get-started/self-hosting/install.mdx, \"Set up "+
				"Postgres\")", t.setting)
		}
	}
	for _, t := range ts {
		if err := migrate.Up(ctx, log, t.url, t.sources); err != nil {
			return fmt.Errorf("%s: %w", t.setting, err)
		}
		if err := publish(ctx, t); err != nil {
			return fmt.Errorf("%s: %w", t.setting, err)
		}
		log.InfoContext(ctx, "migrated", "database", t.setting, "schemas", len(t.sources),
			"database_host", database.HostKind(t.url))
	}
	return nil
}

// publish writes what t's services carry in the binary (service.Publisher) into its database, as its owner, once its
// migrations are: Harbinger's own apps, into the apps registry.
func publish(ctx context.Context, t target) error {
	if len(t.publishers) == 0 {
		return nil
	}
	conn, err := pgx.Connect(ctx, t.url)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, p := range t.publishers {
		if err := p.Publish(ctx, conn); err != nil {
			return err
		}
	}
	return nil
}

// databaseHosts writes which kind of host each of the API's database URLs names, or that it isn't set: never the URL,
// a secret. On a Machine, `fly ssh console --app harbinger-staging-api -C "/harbinger database-hosts"` checks the
// app's secrets.
func databaseHosts(w io.Writer, getenv func(string) string) {
	settings := []string{"DATABASE_URL", "DATABASE_OWNER_URL", "DATABASE_DIRECT_URL"}
	for _, name := range names() { // a service's own, only where it has one
		for _, what := range []string{"DATABASE_URL", "DATABASE_OWNER_URL", "DATABASE_DIRECT_URL"} {
			if setting := config.ServiceSetting(name, what); getenv(setting) != "" {
				settings = append(settings, setting)
			}
		}
	}
	for _, name := range settings {
		kind := "not set"
		if u := getenv(name); u != "" {
			kind = database.HostKind(u)
		}
		_, _ = fmt.Fprintf(w, "%s: %s\n", name, kind)
	}
}

// pwnedPasswords is where identity checks new passwords against known breaches: BREACH_CHECK_URL, the API's origin
// (identity.PwnedPasswordsURL deployed, a fake in tests). Locally it defaults to the real one; anywhere else it must be
// set, like every other setting.
func pwnedPasswords(getenv func(string) string, env config.Env) (identity.PwnedPasswords, error) {
	origin, err := config.LocalDefault(getenv, env, "BREACH_CHECK_URL", identity.PwnedPasswordsURL)
	if err != nil {
		return identity.PwnedPasswords{}, err
	}
	if u, err := url.Parse(origin); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
		strings.TrimSuffix(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return identity.PwnedPasswords{}, fmt.Errorf("BREACH_CHECK_URL is not an origin: it takes %s",
			identity.PwnedPasswordsURL)
	}
	return identity.PwnedPasswords{URL: strings.TrimSuffix(origin, "/")}, nil
}

// runHealthcheck asks this machine's API (PORT) for /livez, or with --internal its internal listener (INTERNAL_PORT).
// With nothing said, a process whose SERVICES leaves the API out is asked on its internal listener, its only one, so
// the image's health check holds for every process it runs.
func runHealthcheck(ctx context.Context, getenv func(string) string, args []string) error {
	switch {
	case len(args) == 0 && getenv("INTERNAL_PORT") != "" && withoutAPI(getenv("SERVICES")):
		return healthcheck(ctx, getenv("INTERNAL_PORT"))
	case len(args) == 0:
		return healthcheck(ctx, getenv("PORT"))
	case len(args) == 1 && args[0] == "--internal" && getenv("INTERNAL_PORT") != "":
		return healthcheck(ctx, getenv("INTERNAL_PORT"))
	}
	return errors.New("usage: harbinger healthcheck [--internal], --internal with INTERNAL_PORT set")
}

// withoutAPI reports whether a SERVICES value leaves the API out: it's set, and names neither api nor all.
func withoutAPI(services string) bool {
	if strings.TrimSpace(services) == "" {
		return false
	}
	for name := range strings.SplitSeq(services, ",") {
		if n := strings.TrimSpace(name); n == config.RoleAPI || n == config.All {
			return false
		}
	}
	return true
}

// serviceTokenKey makes a service token key pair (internal/servicetoken): the signing key goes into the file args
// names, made with only its owner able to read it and never over one that exists, as the setting's line to import
// (fly secrets import < file); the public key, which isn't a secret, is written to out. The signing key is never
// printed.
func serviceTokenKey(args []string, out io.Writer) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: harbinger service-token-key <file>: the signing key goes into the file, the " +
			"public key to stdout")
	}
	key, public := servicetoken.NewKey()
	// The operator's own path, on their own machine: where they asked for the key to go.
	f, err := os.OpenFile(args[0], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the operator's path
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(f, "%s=%s\n", servicetoken.SigningKeySetting, key); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s: the signing key, for %s; add the public key to %s wherever this key's tokens "+
		"are taken:\n%s\n", args[0], servicetoken.SigningKeySetting, servicetoken.PublicKeysSetting, public)
	return err
}

func healthcheck(ctx context.Context, port string) error {
	if port == "" {
		port = "8080"
	}
	live := "http://127.0.0.1:" + port + server.LivePath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, live, http.NoBody)
	if err != nil {
		return fmt.Errorf("unhealthy: %w", err)
	}
	c := http.Client{Timeout: 2 * time.Second}
	res, err := c.Do(req)
	if err != nil {
		return fmt.Errorf("unhealthy: %w", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: %s", res.Status)
	}
	return nil
}

// messagingTransports are each channel's transport, as the install's settings say: nil for none.
func messagingTransports(m config.Messaging) (email, sms messaging.Transport) {
	switch m.Email {
	case config.MessagingResend:
		email = messaging.NewResend(m.ResendAPIKey, m.ResendAPIURL)
	case config.MessagingLog:
		email = messaging.NewLogTransport()
	}
	switch m.SMS {
	case config.MessagingTwilio:
		sms = messaging.NewTwilio(m.TwilioAccountSID, m.TwilioAuthToken, m.TwilioAPIURL)
	case config.MessagingLog:
		sms = messaging.NewLogTransport()
	}
	return email, sms
}
