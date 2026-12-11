# places

The core's addresses: each place once in a workspace, by its match key, with its stored point, the point's precision
and source, the time zone there and the jurisdictions containing it. Geocoding is behind a provider
([`internal/geo`](../../internal/geo/geo.go)), and off every read path. How it works, and why:
[Places and geocoding](../../docs/engineering/places.md). Start with [`places.go`](places.go).

| What                  | How                                                                                                                        |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| Suggestions           | `GET /address-suggestions?q=`: the geocoder's, with its attribution; nothing kept, none without a geocoder                 |
| Finding or adding one | `POST /addresses`: the address of the match key (200), or a new one (201), seed-geocoded once in the request               |
| Reading               | `GET /addresses/{id}`, `/addresses` (near a point, with `within_metres`), `/addresses/changes`, `/addresses/{id}/geocodes` |
| In an area            | `POST /address-searches` with a GeoJSON Polygon or MultiPolygon                                                            |
| A person's word       | `PATCH /addresses/{id}`: a `pin` where nothing finer places it (or `on_site`), `validation: overridden`                    |
| In the background     | `places.geocode` per address (point, zone, jurisdictions, verdict); `places.upkeep` daily (license expiry, refreshes)      |
| Offline clients       | Client-made IDs, `Idempotency-Key`, `version` and If-Match, and the changes feed                                           |

## Its seams

- **Other services** reach it through [`client`](client/client.go): `Resolve` (find or add an address), `Lookup` (by
  ID), `Near` and `Within`; and `Address.CheckPin` for a use's entrance pin. With `PLACES_URL` set they call Places'
  process.
- **Customers** resolves each place's address through the client and copies its point, precision, source and zone.
- **The geocoder** is `GEOCODER_URL`: Nominatim's origin, `none`, or, locally and in tests, `fake`.

What's still to come is in [Open work](../../docs/engineering/open-work.md#places-the-rest).
