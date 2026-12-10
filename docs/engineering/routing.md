---
title: The routing engine
description: "How stops are ordered and assigned to vehicles: our model, the engine behind it, its fallback, and its settings."
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

Routing orders and assigns stops for vehicles on the road: which vehicle visits which stop, in what order and when,
within each stop's time windows and each vehicle's shift, skills, capacity and most stops in a day. It's the engine
the product's [routing](../product/universal-capabilities.md#routing) is built on, in
[`internal/routing`](../../internal/routing/routing.go), and any service may plan with it.

## The model is ours

A `Problem` is a day: its `Vehicles` and the `Stops` to visit. A `Solver` turns it into a `Plan`. Nothing of an
engine's own model reaches a caller, so an engine can be swapped without the product noticing.

- **A stop** has the caller's ID (opaque, handed back as given), a place, how long its job takes, any number of time
  windows the job may start in (none is any time), the skills a vehicle needs for it, a load, and optionally the one
  vehicle it's pinned to, such as a recurring job that keeps its person.
- **A vehicle** has the caller's ID, where its day starts and ends, its shift, its skills, its capacity and the most
  stops it takes in a day.
- **A plan** is a route per vehicle with stops, each visit with its arrival, its start (after waiting for its window)
  and its departure, and the driving from the stop before, with the route's totals; and every stop it couldn't place,
  with the reason in words. Every stop is in exactly one of the two: **nothing is dropped silently**.

Ordering one vehicle's stops from where it is, is a problem with one vehicle. Weekday and territory planning, which
days each stop is visited across a cycle, sits above this, and hands each day to it.

A solve is a pure function of its problem, so it's safe to retry, and needs no idempotency key of its own: a caller
taking an offline client's request keeps that request's key and version, and gets the same plan for the same day.

## Two solvers

| Solver                   | What                                                                                                                                                                              | When                                        |
| ------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------- |
| `Engine`                 | Travel times on real roads from [Valhalla](https://github.com/valhalla/valhalla) (MIT), then a solve by [VROOM](https://github.com/VROOM-Project/vroom) (BSD-2): both open source | `ROUTING_TRAVEL_URL` names Valhalla         |
| `Straight`, the fallback | Nearest neighbour on straight lines: again and again, the vehicle and stop whose job can start soonest, keeping every rule. Plain, and far from optimal                           | `ROUTING_TRAVEL_URL=none`, or unset locally |

The engine asks Valhalla for the matrix of travel between every place in the problem (its `sources_to_targets`
action, a few rows at a time under its limit of pairs per request), then gives VROOM the problem with that matrix:
VROOM needs no map of its own. A pin is a skill only its vehicle has. A pair of places no road joins is
unreachable, and a stop no vehicle can reach comes back unplaced, saying so.

**It fails closed.** Where an engine is configured and doesn't answer, or fails, the solve is an error
(`routing.ErrUnavailable`, which a service answers as 503), never a plan on straight lines. Straight lines are used
only where nobody configured an engine, and outside local that has to be said outright, with `none`.

## The settings

| Setting              | What                                                                                                                      |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| `ROUTING_TRAVEL_URL` | Valhalla's origin on the private network, or `none` for straight lines. Required outside local; locally, unset is `none`. |
| `ROUTING_SOLVER_URL` | VROOM's origin (its HTTP front, vroom-express) on the private network. Required with an engine.                           |

Both are sidecars on a private network, never on the internet, so plain `http` is taken. The
[settings reference](../../web/docs/content/docs/get-started/self-hosting/settings.mdx) has both.

## Checking it

`harbinger routing check` plans a small made-up day with whatever the process is configured with, and prints each
route and each stop it couldn't place. With an engine, it asks Valhalla for a matrix first, so a failure says which
sidecar it was. Run on an API Machine, it proves the API reaches the engine over the private network.
