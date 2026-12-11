---
title: Places and geocoding
description: "How addresses are kept once, placed on the map behind a provider, stored with precision and source, and read without calling one."
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

Places keeps a workspace's addresses: each place once, by its match key, with the point it's at, how closely that
point picks it out, where the point came from, and the time zone there. Everything that needs to know where something
is (a customer's place, a site, routing, dispatch, maps) reads the stored point. Nothing on a read path calls a
geocoder. It's the core's half of [time, place and money](time-place-money.md#addresses), in
[`services/places`](../../services/places/README.md) and [`internal/geo`](../../internal/geo/geo.go).

## One address, many uses

An address is a row in `places.addresses`, unique in the workspace by its **match key**: the country, the lines and
the unit, normalized (case, whitespace, street and unit words made uniform, punctuation dropped) by
[`geo.MatchKey`](../../internal/geo/matchkey.go). `1000 North King Street, Suite 200` and `1000 N King St Ste 200`
are one address. A customer's place, a site or a room is a **use** of it, kept by the app that owns it, naming the
address by its ID (`addr_…`).

Finding or adding one is a single call, `POST /workspaces/{id}/addresses`, or `client.Resolve` from another service:
the address there already (200), or a new one (201). Two people adding the same address at once get one row: the
insert is `ON CONFLICT (tenant_id, match_key) DO NOTHING`, and the loser reads the winner's.

Kept beside the address as first entered (ours for good):

| Field                       | What                                                                                                              |
| --------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `location`                  | The stored point, its `precision` and `source`, and when it was found; null until something places it             |
| `pin_radius_metres`         | How far a use's entrance pin may be from the point: 50 at the rooftop, 100 for a lot, 300 for a street, 0 coarser |
| `zone`                      | The IANA time zone at the point, from the point itself, never from the postal city                                |
| `jurisdiction`              | The country, region, county and municipality whose boundaries contain the point, apart from the postal locality   |
| `validation`                | `unvalidated`, `validated`, `needs_review`, `customer_asserted` or `overridden`                                   |
| `place_ref`, `standardized` | The provider's reference to the place, and its form of the address, each for as long as its license allows        |

## Precision and source

Every point says how good it is and where it came from:

- **Precision** is `rooftop`, `parcel`, `street`, `locality` or `postal_code`. Street or finer may be routed to;
  coarser is a town or a postal area's centre, shown for what it is and never routed to as if it were a door.
- **Source** is the geocoder's key (`nominatim`), `person_pin` for a point a person placed, or `sample` for seeded
  data.

Each provider's answer is an **observation**, a row of `places.geocodes` with its point, precision, reference,
standardized form, and how long its license lets us keep it. The address's point is chosen from the observations by
rule, never overwritten by the last answer: a person's pin first, then the finest precision, then the newest; and only
from an observation we may keep and build on.

A person's pin becomes the address's own point (`PATCH .../addresses/{id}` with `pin`) only where nothing else places
it: no point, or one too coarse to hold a pin, or with `on_site`, a person there confirming it. Otherwise a pin
belongs to the use: a customer's place keeps its entrance pin itself, checked against the address's radius
(`client.Address.CheckPin`), and a pin too far is 422.

## Behind a provider

Geocoding, reverse geocoding (the jurisdictions at a point) and suggestions while typing are one contract,
`geo.Geocoder`: a key, the attribution its data asks, `Geocode`, `Reverse` and `Suggest`. Each answer carries its
`Retention`: forever, for a contract's term, N days, or not to be built on at all.

| Adapter     | What                                                                                                           |
| ----------- | -------------------------------------------------------------------------------------------------------------- |
| `Nominatim` | The open-source geocoder over OpenStreetMap, which you run. Its answers are ours to keep, with its attribution |
| `Fake`      | A stand-in that calls nothing: a few known addresses to the rooftop, the rest to the street. Local and tests   |

The Nominatim adapter's tests run against answers recorded from Nominatim itself
([`internal/geo/testdata/nominatim`](../../internal/geo/testdata/nominatim)); no test calls a geocoder.

### What's on the request's path

Two calls, no more:

1. **Suggestions while typing**, `GET .../address-suggestions?q=…`: nothing is kept. No geocoder, or none matching,
   is an empty list; a geocoder that doesn't answer is 503, and the address is typed in full.
2. **One seed geocode** when a new address is added, with a 3-second limit: the point the person confirms a pin
   against. A seed that fails or times out leaves the address without a point, and the job tries again.

Everything else runs in the background, on Places' own queue ([background jobs](architecture.md#background-jobs)):

- **`places.geocode`**, keyed by the address so a retry places it once: geocodes it, keeps the observation, chooses
  the point, sets the zone, asks `Reverse` for the jurisdictions, and gives the verdict (`validated`, or
  `needs_review` when the point is too coarse or the postal code differs).
- **`places.upkeep`**, daily per workspace: deletes observations past what their license allows and chooses each
  address's point again without them; drops standardized forms past theirs; and queues the oldest slice (100) of
  place references a year old, and of addresses no provider has confirmed, rechecked monthly, to be placed again.

## Finding addresses in an area

`GET .../addresses?near_latitude=…&near_longitude=…&within_metres=…` and `POST .../address-searches` with a GeoJSON
`Polygon` or `MultiPolygon` find the addresses whose stored point is inside; `client.Near` and `client.Within` do the
same for another service. Points are indexed by `(tenant_id, latitude, longitude)`, a plain B-tree: a search narrows
to the area's bounding box there and tests each point exactly in Go (ray casting, holes respected), so it runs on any
Postgres. PostGIS takes that index's place when areas and their membership are built.

## Capturing an address

The web app's `AddressCapture` (`web/app/app/[workspace]/(workspace)/_places/address-capture.tsx`) is the shared
form, used by a customer's place:

1. **Find it as you type**, from the workspace's geocoder, with its attribution; typing it in yourself is always the
   last option, and the fields are always there.
2. **Its parts**, in its country's shape, each with its autofill token.
3. **On the map**: Places finds or adds the address and says where it is and how closely, and the person may put an
   entrance pin, within the radius. The pin is two coordinates; a map takes their place.
4. **Save**: the customer's place names the address and copies its point, precision, source and zone, or the pin.

## Settings

| Setting        | What                                                                                                                |
| -------------- | ------------------------------------------------------------------------------------------------------------------- |
| `GEOCODER_URL` | Nominatim's origin on your private network, `none`, or `fake` (local and tests only). Required outside local        |
| `PLACES_URL`   | Where another process runs the places service, as every service's `<NAME>_URL`; unset, it runs in the API's process |

Without a geocoder (`none`), addresses are still kept, by match key, and placed by people's pins.

## Running it locally

Locally, with nothing set, the fake geocoder answers. For Nominatim itself:

```sh
make geocoder   # Nominatim on :8088; its first start imports the region, a few minutes, before it answers
```

Then run the API with `GEOCODER_URL=http://127.0.0.1:8088`. `make up` and `make dev` leave it out, and `make down`
stops it with the rest. It's the same region's extract as the routing engine's, from Geofabrik.
