package main

import (
	"context"
	"uuid"

	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/typeid"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
	salesclient "github.com/flagon-io/harbinger/services/sales/client"
)

// recordDirectory is every object whose records have a life (docs/engineering/records-life.md): tags, tasks and a
// timeline. Each object's owner, asked through its client, says which of its records the caller may read, and names
// them; one in the trash isn't readable.
func (p platform) recordDirectory() *recordref.Directory {
	return recordref.NewDirectory(
		recordref.Object{Key: "customers.customer", Prefix: "customer", Owner: customersOwner{p.customersClient}},
		recordref.Object{Key: "contacts.contact", Prefix: "contact", Owner: contactsOwner{p.contactsClient}},
		recordref.Object{Key: salesclient.DealObject, Prefix: "deal", Owner: dealsOwner{p.salesClient}},
		recordref.Object{Key: "fieldservice.job", Prefix: "job", Owner: jobsOwner{p.fieldserviceClient}},
		recordref.Object{Key: "custom.*", Prefix: "rec", Owner: customOwner{p.recordsClient}},
	)
}

type customersOwner struct{ c *customersclient.Client }

func (o customersOwner) Readable(ctx context.Context, ws uuid.UUID, _ string, ids []uuid.UUID) (map[uuid.UUID]string,
	error) {
	found, err := o.c.Lookup(ctx, ws, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(found))
	for id, c := range found {
		if !c.Deleted {
			out[id] = c.Name
		}
	}
	return out, nil
}

type contactsOwner struct{ c *contactsclient.Client }

func (o contactsOwner) Readable(ctx context.Context, ws uuid.UUID, _ string, ids []uuid.UUID) (map[uuid.UUID]string,
	error) {
	found, err := o.c.Lookup(ctx, ws, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(found))
	for id, c := range found {
		if !c.Deleted {
			out[id] = c.Name
		}
	}
	return out, nil
}

type dealsOwner struct{ c *salesclient.Client }

func (o dealsOwner) Readable(ctx context.Context, ws uuid.UUID, _ string, ids []uuid.UUID) (map[uuid.UUID]string,
	error) {
	found, err := o.c.Lookup(ctx, ws, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(found))
	for id, d := range found {
		if !d.Deleted {
			out[id] = d.Name
		}
	}
	return out, nil
}

// jobsOwner asks the field service, which answers in the request's workspace, the one its service token carries.
type jobsOwner struct{ c *fieldserviceclient.Client }

func (o jobsOwner) Readable(ctx context.Context, _ uuid.UUID, _ string, ids []uuid.UUID) (map[uuid.UUID]string,
	error) {
	jobIDs := make([]typeid.JobID, 0, len(ids))
	for _, id := range ids {
		jobIDs = append(jobIDs, typeid.JobID(id))
	}
	found, err := o.c.Jobs(ctx, jobIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(found))
	for id, j := range found {
		out[id.UUID()] = j.Summary
	}
	return out, nil
}

type customOwner struct{ c *recordsclient.Client }

func (o customOwner) Readable(ctx context.Context, ws uuid.UUID, object string, ids []uuid.UUID) (
	map[uuid.UUID]string, error) {
	return o.c.Names(ctx, ws, object, ids)
}
