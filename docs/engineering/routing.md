---
title: The routing engine
description: "How stops are ordered and assigned to vehicles: our model, the engine behind it, its fallback, and its settings."
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-11
---

Routing orders and assigns stops for vehicles on the road: which vehicle visits which stop, in what order and when,
within each stop's time windows and each vehicle's shift, skills, capacity and most stops in a day. It's the engine
the product's [routing](../product/universal-capabilities.md#routing) is built on, in
[`internal/routing`](../../internal/routing/routing.go), and any service may plan with it.

## The model is ours

A `Problem` is a day: its `Vehicles` and the `Stops` to visit. A `Solver` turns it into a `Plan`. Nothing of an
engine's own model reaches a caller, so an engine can be swapped without the product noticing.

- **A stop** has the caller's ID (opaque, handed back as given), a place, how long its job takes, any number of time
  windows the job may start in (none is any time), the skills a vehicle needs for it, a load, a priority from 0 to 100
  (when a day can't hold everything, the higher are placed first), and optionally the one vehicle it's pinned to, such
  as a recurring job that keeps its person. A visit kept where it is (locked, or under way) is a stop pinned to its
  vehicle with a window of one instant, its start.
- **A vehicle** has the caller's ID, where its day starts and ends, its shift, its skills, its capacity, the most
  stops it takes in a day, and its breaks: each a length, and the window it may start in.
- **A plan** is a route per vehicle with stops, each visit with its arrival, its start (after waiting for its window)
  and its departure, and the driving from the stop before, with the route's breaks and totals; and every stop it couldn't place,
  with the reason in words. Every stop is in exactly one of the two: **nothing is dropped silently**.

[Routing's service](../../services/routing/README.md) builds a day's problem from the core's records: Scheduling's
roster gives the vehicles (each resource's open hours that day as its shift, the gaps in them its breaks, its skills
and home), and Field service's visits the stops (arrival windows, local times in the place's zone, become instants
there, at the engine's edge).

Ordering one vehicle's stops from where it is, is a problem with one vehicle. Weekday and territory planning, which
days each stop is visited across a cycle, sits above this, and hands each day to it.

A solve is a pure function of its problem, so it's safe to retry, and needs no idempotency key of its own: a caller
taking an offline client's request keeps that request's key and version, and gets the same plan for the same day.

## Two solvers

| Solver                   | What                                                                                                                                                                                                                                                                                         | When                                        |
| ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------- |
| `Engine`                 | Travel times on real roads from [Valhalla](https://github.com/valhalla/valhalla) (MIT), then a solve by [VROOM](https://github.com/VROOM-Project/vroom) (BSD-2): both open source                                                                                                            | `ROUTING_TRAVEL_URL` names Valhalla         |
| `Straight`, the fallback | Nearest neighbour on straight lines: again and again, among the most urgent stops left, the vehicle and stop whose job can start soonest, keeping every rule (a break taken before a job that would run past it, and no stop held at its time pushed out of it). Plain, and far from optimal | `ROUTING_TRAVEL_URL=none`, or unset locally |

The engine asks Valhalla for the matrix of travel between every place in the problem (its `sources_to_targets`
action, a few rows at a time under its limit of pairs per request), then gives VROOM the problem with that matrix:
VROOM needs no map of its own. A pin is a skill only its vehicle has; a priority is VROOM's own (0 to 100), and a
break VROOM's, with its window and service. A pair of places no road joins is
unreachable, and a stop no vehicle can reach comes back unplaced, saying so.

**It fails closed.** Where an engine is configured and doesn't answer, or fails, the solve is an error
(`routing.ErrUnavailable`, which a service answers as 503), never a plan on straight lines. Straight lines are used
only where nobody configured an engine, and outside local that has to be said outright, with `none`.

## The settings

| Setting              | What                                                                                                                      |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| `ROUTING_TRAVEL_URL` | Valhalla's origin on the private network, or `none` for straight lines. Required outside local; locally, unset is `none`. |
| `ROUTING_SOLVER_URL` | VROOM's origin (its HTTP front, `cmd/routing-solver`) on the private network. Required with an engine.                    |

Both are sidecars on a private network, never on the internet, so plain `http` is taken. The
[settings reference](../../web/docs/content/docs/get-started/self-hosting/settings.mdx) has both.

## Checking it

`harbinger routing check` plans a small made-up day with whatever the process is configured with, and prints each
route and each stop it couldn't place. With an engine, it asks Valhalla for a matrix first, so a failure says which
sidecar it was. Run on an API Machine, it proves the API reaches the engine over the private network.

## The sidecars

| Sidecar      | Image                                                                          | What                                                                                                                                                                 |
| ------------ | ------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Travel times | [`.docker/routing.Dockerfile`](../../.docker/routing.Dockerfile)               | Valhalla, with the region's road tiles built into the image. Its matrix limits are raised, so a day of a few hundred stops is one request                            |
| The solver   | [`.docker/routing-solver.Dockerfile`](../../.docker/routing-solver.Dockerfile) | VROOM, built from its release, behind [`cmd/routing-solver`](../../cmd/routing-solver/main.go): `POST /` takes a problem and answers VROOM's solution, `GET /health` |

The solver's front runs the `vroom` binary once a solve, the problem on its standard input, a few at once (past that,
503), and logs each solve's time and size, never its places. It needs `PORT` and `VROOM_PATH`, which its image sets.

Valhalla answers `GET /status`. Both are small: at rest, Valhalla holds about 50 MB for the region, and the solver
about 5 MB.

## The region

The travel times cover one region of OpenStreetMap, built into Valhalla's image, never the whole country, so it fits a
small Machine and builds in CI in a few minutes:

| Region              | Extract                                                                                          | Size                             |
| ------------------- | ------------------------------------------------------------------------------------------------ | -------------------------------- |
| Delaware, in the US | Geofabrik's `north-america/us/delaware`, `delaware-261201` (1 December 2026), checked by SHA-256 | 22 MB of map data, 1 GB of image |

The demo's places are in New Castle County's suburbs, around Wilmington and Newark: latitude 39.62 to 39.82, longitude
-75.80 to -75.50. A stop outside the region has no road to it, and comes back unplaced, saying so.

**Another region is a change of build arguments**, in `.docker/routing.Dockerfile`: `OSM_REGION` (Geofabrik's path),
`OSM_EXTRACT` (a dated extract it keeps; the first of each month is kept for months) and `OSM_SHA256` (that file's
checksum). The extract is downloaded and its tiles built only when the image is: CI's build cache keeps the tiles until
the arguments change, a deploy never builds them, and nothing downloads map data at runtime. A larger region needs a
larger Machine: Valhalla's memory grows with the tiles it maps.

## Running it locally

Locally, with nothing set, routes are ordered on straight lines. For the engine itself:

```sh
make routing   # Valhalla on :8002, the solver on :3100; the first build takes a few minutes
```

Then run the API with `ROUTING_TRAVEL_URL=http://127.0.0.1:8002` and `ROUTING_SOLVER_URL=http://127.0.0.1:3100`, and
check it with `go run ./cmd/harbinger routing check`. `make up` and `make dev` leave them out, and `make down` stops
them with the rest.

The tests use fakes that speak Valhalla's and VROOM's formats. One test runs against the real sidecars, when asked:

```sh
HARBINGER_TEST_ROUTING_TRAVEL_URL=http://127.0.0.1:8002 HARBINGER_TEST_ROUTING_SOLVER_URL=http://127.0.0.1:3100   go test ./internal/routing -run RealSidecars
```

## Where it runs

In staging, each sidecar is a Fly app of its own, private, on Flycast alone
([deployment](deployment.md#what-runs-where)): `harbinger-staging-routing` (Valhalla, `shared-cpu-1x`, 512 MB) and
`harbinger-staging-routing-solver` (the solver, `shared-cpu-1x`, 256 MB), each stopped when idle and started by the
next request. Two small apps rather than one: each image stays its own project's, and each scales and restarts alone.

What they cost, in `iad`:

| While             | Valhalla    | The solver  | In all                                            |
| ----------------- | ----------- | ----------- | ------------------------------------------------- |
| Stopped (at rest) | about $0.15 | about $0.03 | under $0.20 a month, the stopped Machines' images |
| Running all month | about $3.30 | about $2.00 | about $5.30 a month                               |

A demo day running a few hours costs cents. Production's apps are created at launch, the same size.
