# Compatibility with OData versions

The plugin supports OData V2, V3 and V4. This document explains how the versions are told apart, which differences the
plugin handles and what is known about real services.

## How the version is detected

V2 and V3 use the same filter syntax, so the plugin only distinguishes V4 from older versions. With the setting `Auto`,
which also applies if no version is configured, it works as follows:

1. The first query uses the V4 syntax.
2. The format of the response tells the version, this also applies to errors.
3. If the format is not conclusive, the version header is used. If an error contains no hint at all, the service root is
   requested once. Otherwise V4 is assumed.
4. If the service uses an older version, the query is repeated once, provided its filter has to be written differently.

The result is kept in memory until the data source is changed or the plugin is restarted. Later responses can correct
it, e.g. after an update of the service. Only successful responses and the status codes 400 and 500 are considered,
because other errors often originate from a gateway.

| Hint                        | V4                             | V2 and V3                        |
|-----------------------------|--------------------------------|----------------------------------|
| Result                      | `@odata.context` or `@context` | `d` or `odata.metadata`          |
| Error                       | `error` with `message` as text | `error` with `message` as object |
| Error in V3 without verbose |                                | `odata.error`                    |
| Header, used as fallback    | `OData-Version`                | `DataServiceVersion`             |

### Why the format comes first

In December 2026 the hints were compared with the metadata of 86 public services, 83 of them allowed to query entities.
Neither the format nor the header was ever wrong, but the header was missing more often. In V2 it is only recommended by
the specification.

| Response            | Format   | Header   |
|---------------------|----------|----------|
| Entities, V4        | 48 of 48 | 46 of 48 |
| Entities, V2 and V3 | 35 of 35 | 28 of 35 |
| Error, V4           | 44 of 48 | 43 of 48 |
| Error, V2 and V3    | 33 of 35 | 27 of 35 |

The exact form of the response is not remembered. 10 of 16 services with a `d` object switched between `"d": [...]` and
`"d": {"results": [...]}` depending on the query.

The `Version` attribute of `$metadata` is `1.0` for both V2 and V3, and the document can be very large.

## Filter syntax

| Type                 | V4                     | V2 and V3                              |
|----------------------|------------------------|----------------------------------------|
| `Edm.DateTimeOffset` | `2024-01-31T12:00:00Z` | `datetimeoffset'2024-01-31T12:00:00Z'` |
| `Edm.DateTime`       | not available          | `datetime'2024-01-31T12:00:00'`        |
| `Edm.Date`           | `2024-01-31`           | not available                          |
| `Edm.Int64`          | `42`                   | `42L`                                  |
| `Edm.Decimal`        | `12.34`                | `12.34M`                               |
| `Edm.Single`         | `0.15`                 | `0.15f`                                |
| `Edm.Double`         | `1.5`                  | `1.5d`                                 |
| `Edm.Guid`           | `1234...`              | `guid'1234...'`                        |
| `Edm.String`         | `'text'`               | `'text'`                               |

Boolean values and smaller integers are written the same way in all versions.

The plugin only adds prefixes and suffixes to plain values. Values such as `null` or `datetime'2024-01-31T12:00:00'` are
sent as entered, because dashboards created with release 1.2.1 or earlier may contain them.

The prefixes and suffixes matter. Northwind V3 rejects `Freight gt 100.5` and silently returns nothing for
`Discount eq 0.15`.

Regular expressions in ad hoc filters use the function `matchesPattern`, which OData 4.01 introduced. The local test
server supports it, Northwind V2 and V4 report an unknown function.

## Values

- V2 returns times as `/Date(<milliseconds>)/`. With an offset, e.g. `/Date(1591108237970+0120)/`, the milliseconds are
  local time, so the offset in minutes has to be subtracted to get UTC.
- `Edm.DateTime` contains no time zone and is interpreted as UTC unless another time zone is configured. Values which
  state a time zone anyway are not affected by this setting.
- When daylight saving time ends, one hour occurs twice. `Edm.DateTime` values in this hour are ambiguous and are
  assigned to one of both possible times. Queries whose time range starts or ends in this hour can miss rows, and time
  ranges of less than an hour can return nothing at all.
- Grafana transfers times as nanoseconds in 64 bits, which covers 1677-09-21 to 2262-04-11. Times outside this range are
  shown as empty values, e.g. the placeholders `9999-12-31` and `0001-01-01`.
- V2 returns `Edm.Int64`, `Edm.Decimal` and `Edm.Double` as strings, some V4 services do this as well.
- Types without special handling are shown as text, e.g. `Edm.Binary`, `Edm.Duration`, `Edm.Time`, `Edm.TimeOfDay`,
  `Edm.Stream` and geographic types.

## Pages

Services may return a part of the result and link to the next page. The plugin follows these links up to the row limit
of the query or the data source.

| Version           | Link to the next page                       | Form in the tested services |
|-------------------|---------------------------------------------|-----------------------------|
| V4                | `@odata.nextLink`, in 4.01 also `@nextLink` | Relative                    |
| V3                | `odata.nextLink`                            | Relative                    |
| V2 and V3 verbose | `__next` in `d`                             | Absolute                    |

Relative links are resolved against the context URL of the response, otherwise against the URL of the request. The
plugin only follows links to the scheme, host and port of the data source URL, so credentials are not sent elsewhere.
Parameters of the data source URL that a link leaves out are added again, because Northwind drops unknown parameters.

With `Top`, the plugin stops as soon as it has this many entities. Some services treat `$top` as page size and link
further pages, e.g. Microsoft Graph.

### Order across pages

A service has to sort the entities across pages in a unique order, otherwise entities with the same value at the
border of a page can be lost or repeated. The services differ:

- ASP.NET Core OData, SAP CAP and WCF Data Services add the key properties themselves. Northwind V2 and V3 return all
  830 orders sorted by `ShipCountry` (measured).
- Northwind V4 links the next page only with the value of the order, e.g. `$skiptoken='Denmark'` for customers sorted
  by `Country`, and returns 768 of 830 orders sorted by `ShipCountry` (measured).
- Microsoft Dataverse asks clients to include unique values in the order.

With the data source setting `Stable order`, on by default, the plugin adds the key properties of the entity set as last
order, e.g. `$orderby=ShipCountry asc,OrderID asc`. Northwind V4 then returns all 830 orders.

## Known services

The integration tests use the following services, see [DEVELOPING.md](DEVELOPING.md#integration-tests).

| Service                                                                        | Version | Covers                                       | Peculiarities                                                                     |
|--------------------------------------------------------------------------------|---------|----------------------------------------------|-----------------------------------------------------------------------------------|
| [Northwind](https://services.odata.org/V2/Northwind/Northwind.svc)             | V2      | `DateTime`, `Decimal`, `Single`              | The version header is `1.0`                                                       |
| [Northwind](https://services.odata.org/V3/Northwind/Northwind.svc)             | V3      | `DateTime`, `Decimal`, `Single`              |                                                                                   |
| [Northwind](https://services.odata.org/V4/Northwind/Northwind.svc)             | V4      | `DateTimeOffset`, `Decimal`, `Single`        |                                                                                   |
| [OData demo](https://services.odata.org/V3/OData/OData.svc)                    | V3      | `DateTime`, `Double`, `Int16`, `Guid`        |                                                                                   |
| [OData demo](https://services.odata.org/V4/OData/OData.svc)                    | V4      | `DateTimeOffset`, `Double`, `Int16`, `Guid`  |                                                                                   |
| [Swiss Parliament](https://ws.parlament.ch/odata.svc)                          | V2      | `Int64`                                      | `$top=0` with `$inlinecount` fails, so the tests use `$top=1`                     |
| [Dutch Parliament](https://gegevensmagazijn.tweedekamer.nl/OData/v4/2.0)       | V4      | `Date`                                       | Rejects a time of day in filters on `Edm.Date`                                    |
| [USGS Water Data](https://dashboard.waterdata.usgs.gov/service/cwis/1.0/odata) | V4      | `Int64`                                      | `/$count` starts with a byte order mark, the IDs have been reassigned in the past |
| Local test server                                                              | V2, V4  | All types of the entity set `TestPrimitives` | The V2 endpoint also accepts filters in V4 syntax                                 |

These services are useful to examine special cases manually:

| Service                                                               | Version | Special case                                                                           |
|-----------------------------------------------------------------------|---------|----------------------------------------------------------------------------------------|
| [Danish Parliament](https://oda.ft.dk/api)                            | V3      | Errors contain neither a body nor a version header                                     |
| [City of San Antonio](https://data.sanantonio.gov/datastore/odata3.0) | V3      | Returns JSON only with `$format=json`                                                  |
| [PowerShell Gallery](https://www.powershellgallery.com/api/v2)        | V2      | Returns only XML and rejects `$format=json`, the version header is `3.0`               |
| [WHO Global Health Observatory](https://ghoapi.azureedge.net/api)     | V4      | `$metadata` has a size of about 12 MB                                                  |
| [Swiss Parliament](https://ws.parlament.ch/odata.svc), `Transcript`   | V2      | Contains the same time as `DateTime` in local time and as `DateTimeOffset` with offset |

## Limitations

- Services which do not return JSON are not supported. If a service returns XML, the plugin tries `$format=json` once
  per query and remembers it if it works.
- SAP Gateway and SharePoint have not been tested.
- In SAP Gateway, the developer of a service has to implement `$filter`, `$orderby` and `$top`. A service may ignore
  them, then the filter conditions, `Order by` or `Top` have no effect.
