# Grafana OData Data Source

[![Marketplace](https://img.shields.io/badge/dynamic/json?logo=grafana&query=$.version&url=https://grafana.com/api/plugins/dvelop-odata-datasource&label=Marketplace&prefix=v&color=F47A20)](https://grafana.com/grafana/plugins/dvelop-odata-datasource/)
[![Downloads](https://img.shields.io/badge/dynamic/json?logo=grafana&query=$.downloads&url=https://grafana.com/api/plugins/dvelop-odata-datasource&label=Downloads&color=F47A20)](https://grafana.com/grafana/plugins/dvelop-odata-datasource/)
[![Active instances](https://img.shields.io/badge/dynamic/json?logo=grafana&query=$.activeInstances&url=https://grafana.com/api/plugins/dvelop-odata-datasource&label=Active%20instances&color=F47A20)](https://grafana.com/grafana/plugins/dvelop-odata-datasource/)
[![Grafana](https://img.shields.io/badge/dynamic/json?logo=grafana&query=$.grafanaDependency&url=https://grafana.com/api/plugins/dvelop-odata-datasource&label=Grafana&color=F47A20)](https://grafana.com/grafana/plugins/dvelop-odata-datasource/)
[![Go](https://img.shields.io/github/go-mod/go-version/d-velop/grafana-odata-datasource)](https://github.com/d-velop/grafana-odata-datasource/blob/master/go.mod)
[![CI](https://github.com/d-velop/grafana-odata-datasource/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/d-velop/grafana-odata-datasource/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](https://github.com/d-velop/grafana-odata-datasource/blob/master/LICENSE)

Visualize data from OData data sources with Grafana.

## About
This Grafana data source shows data from services which implement [OData](https://www.odata.org) V2, V3 or V4. It reads
the metadata of the service, so you select entity sets and properties in the query editor instead of writing queries by
hand. The results can be shown as time series, tables and logs, and used for annotations and alert rules.

Requirements:
- Grafana 12.4 or later
- The service provides its metadata (`$metadata`) as XML and its data as JSON

Known limits, improvements are planned:
- Related entities (`$expand`) and aggregation by the service (`$apply`) are not supported
  ([#863](https://github.com/d-velop/grafana-odata-datasource/issues/863)).

See [COMPATIBILITY](https://github.com/d-velop/grafana-odata-datasource/blob/master/COMPATIBILITY.md) for the
differences between the OData versions and the peculiarities of known services.

It was originally developed for internal purposes and is now made available to the open source community.

## Getting started
This example shows the freight costs of orders from
[Northwind](https://services.odata.org/V4/Northwind/Northwind.svc), a public sample service.

1. Install the plugin as described in the
   [plugin catalog](https://grafana.com/grafana/plugins/dvelop-odata-datasource/?tab=installation).
2. Open `Connections` / `Data sources` in Grafana, add a new data source and select `OData`.
3. Enter the name `Northwind` and the URL `https://services.odata.org/V4/Northwind/Northwind.svc`, then click
   `Save & test`. Grafana reports `Data Source is working as expected. Detected OData version: V4.`

   ![Data source settings](https://raw.githubusercontent.com/d-velop/grafana-odata-datasource/master/src/img/DataSource.png)
4. Create a dashboard, add a panel with this data source and set the time range to `1996-07-01` until `1996-12-31`. The
   orders of Northwind date from 1996 to 1998.
5. Select the entity set `Orders` and the time property `OrderDate`. Click `+ Select` and choose `Freight`. The panel
   shows the freight costs of all orders in this period as one line.
6. Choose `ShipVia` in `Series by` to get one line per shipping company.

   ![Query editor](https://raw.githubusercontent.com/d-velop/grafana-odata-datasource/master/src/img/QueryEditor.png)

To show only orders to Germany, click `+ Filter condition` and enter `ShipCountry`, `eq` and `Germany`.

For your own service, enter the URL of its service root and add authentication if necessary. The next sections describe
all settings and query options.

## Data source settings

### URL
Enter the URL of the service root. Query parameters in this URL are sent with every request, e.g. the tenant of the
service:

```
https://odata.example.com/sales/?tenant=42
```

Do not put secrets into the URL, users of Grafana may be able to read it. Use `Custom HTTP Headers` for API keys,
Grafana stores their values encrypted.

### Authentication
`Basic auth`, TLS client certificates and `Custom HTTP Headers` work as in other data sources of Grafana. The plugin
additionally supports:
- `Forward OAuth Identity`: sends the token of the user who is logged in to Grafana
- `Client credentials`: requests a token for the data source, see below

Cookies listed in `Allowed cookies` are forwarded to the OData service.
As with `Forward OAuth Identity`, the requests then also carry the headers Grafana passes to the plugin,
e.g. `X-Grafana-Id` and `X-Dashboard-Uid`.

### OAuth2 client credentials
To request an access token with the OAuth2 client credentials grant, enable `Client credentials` in the section
`OAuth2 client credentials`.
Enter the token URL of the identity provider, the client ID, the client secret and, if required, the scopes separated
by spaces.
The plugin sends the token with every request to the OData service and requests a new one when it expires.
The token replaces other credentials in the `Authorization` header, e.g. those of `Basic auth`.

- Azure AD (Microsoft Entra ID): Use the token URL `https://login.microsoftonline.com/<tenant>/oauth2/v2.0/token` and
  the scope `<application ID URI>/.default`. All scopes must belong to the same API. Some APIs expect a double slash
  before `.default`, see [Microsoft's documentation on scopes](https://learn.microsoft.com/en-us/entra/identity-platform/msal-acquire-cache-tokens).
- Keycloak: Use the token URL `https://<host>/realms/<realm>/protocol/openid-connect/token` and a client with
  `Client authentication` and `Service account roles` enabled. Scopes are optional.

### OData version
The `OData version` setting defines how the plugin communicates with the service. `Auto` is the default and detects the
version from the responses of the service. The result is shown after clicking `Save & test`. If the detection does not
work for your service, select `V2`, `V3` or `V4` explicitly.

### Time zone of Edm.DateTime
Values of type `Edm.DateTime` do not contain a time zone, the plugin interprets them as UTC by default. If your service
stores local times in such properties, select its time zone in the data source setting `Time zone of Edm.DateTime`. The
setting applies to the displayed values and to the time range of the dashboard. Filter values which are entered without
a time zone are sent unchanged.

### URL space encoding
The `URL space encoding` setting can be used to specify the encoding of spaces in URLs. `Percent` uses `%20` (see RFC
3986), while `Plus` uses `+` (used in form data). E.g. `$filter=value%20EQ%201` vs. `$filter=value+EQ+1`.
Some services reject `+`, e.g. SAP CAP answers with status 400. Choose `Percent` for them.

### Stable order
`Stable order` is on by default. If a query uses `Order by`, the plugin adds the key properties of the entity set as
last order, unless the order contains them already. Some services lose or repeat entities between pages if the order is
not unique, e.g. Northwind V4 returns only 768 of 830 orders sorted by `ShipCountry`. The plugin reads the keys once
from the metadata of the service, also for alert rules. If the metadata cannot be loaded, the query runs without them.
Turn the setting off if the service rejects ordering by its keys.

### Row limit
Services may return large results in pages and link to the next page. The plugin follows these links until a query has
at least as many rows as the `Row limit`, 10000 by default. If the limit leaves pages out, the panel shows a warning.
Narrow the time range or the filters, or raise the limit. The plugin only follows links to the host of the data source
URL and adds the parameters of the URL that a link leaves out.
A query can set a limit of its own, see [Row limit of a query](#row-limit-of-a-query).

### Provisioning
All settings can be
[provisioned](https://grafana.com/docs/grafana/latest/administration/provisioning/#data-sources) with a YAML file. Leave
out the settings you do not need:

```yaml
apiVersion: 1
datasources:
  - name: Sales
    type: dvelop-odata-datasource
    access: proxy
    url: https://odata.example.com/sales/?tenant=42
    jsonData:
      odataVersion: Auto # Auto, V2, V3 or V4
      urlSpaceEncoding: '%20' # '+' is the default
      dateTimeTimezone: Europe/Berlin # UTC is the default
      rowLimit: 50000 # 10000 is the default
      httpHeaderName1: X-Api-Key
      oauth2ClientCredentials: true
      oauth2TokenUrl: https://login.example.com/oauth2/token
      oauth2ClientId: grafana
      oauth2Scopes: api://sales/.default
    secureJsonData:
      httpHeaderValue1: $ODATA_API_KEY
      oauth2ClientSecret: $ODATA_CLIENT_SECRET
```

Grafana replaces `$ODATA_API_KEY` and `$ODATA_CLIENT_SECRET` with the environment variables of the same name.

## Queries

### Properties and time range
A query reads the entities of one entity set. `+ Select` adds the properties to show.

With a `Time property`, the plugin only requests entities within the time range of the dashboard, and the time becomes
the first column. Choose `(None)` to ignore the time range, e.g. for a table with master data.

### Filter conditions
`+ Filter condition` limits the entities. If there are several conditions, all of them have to match. The operators are
those of OData: `eq` (equal), `ne` (not equal), `gt` (greater than), `ge` (greater than or equal), `lt` (less than) and
`le` (less than or equal).

- Enter text without quotes, e.g. `Germany`.
- Enter times like `2024-01-31T12:00:00Z` and dates like `2024-01-31`.
- `null` finds entities without a value. This does not work for text properties, there it is compared as text.
- Incomplete conditions are ignored, the panel then shows a warning.

### Dashboard variables
Variables of the type `Query` get their values from the service. Select the entity set and the property in `Value`,
e.g. the entity set `Rooms` and the property `id`. `Text` is optional and selects the property shown in the list, e.g.
the name of the room. Entities without a value are left out. Use filter conditions to limit the list, they can contain
other variables, e.g. to list only the devices of the selected room.

The [row limit](#row-limit) of the data source also limits the list. An entity set with master
data like `Rooms` is a better source than one with many measurements.

Use the variable as filter value, e.g. `room`, `eq` and `$room`. With the option `Multi-value`, `eq` finds entities with
one of the selected values and `ne` those with none of them. `All` removes the filter condition, so it also shows
entities without a value and entities which are not in the list. If the list is limited on purpose, e.g. to customers in
Germany, add the same filter condition to the panel.

### Ad hoc filters
A variable of the type `Ad hoc filters` with the OData data source adds filters to the panels of the dashboard without
changing their queries. The keys are the properties of the entity sets used by the panels. A filter only applies to
panels whose entity set has the property, the other panels stay unchanged. The values offered come from the first
entity set with the property and, as for variables, are limited by the row limit. Other values can be typed.

The operators `=`, `!=`, `<`, `<=`, `>` and `>=` become `eq`, `ne`, `lt`, `le`, `gt` and `ge`. `=|` (one of) and `!=|`
(not one of) accept several values. `=~` and `!~` send a regular expression unchanged to the function `matchesPattern`
of OData 4.01. It uses the syntax of JavaScript and also matches parts of a value, e.g. `room` matches `Bedroom`.
Services with an older OData version report an error.

### Apostrophes in text filters
OData requires apostrophes in text values to be doubled. The plugin does this for filter values of text properties,
e.g. `B's Beverages` becomes `B''s Beverages`. Values with an even number of apostrophes are sent unchanged, so values
with doubled apostrophes keep working. Values of dashboard variables are always doubled. Insert a variable with
`${variable:raw}` if its values already contain doubled apostrophes.

### Order by and Top
`+ Order by` sorts the entities on the service by one or more properties, each `Asc` or `Desc`. It offers only
properties the service can sort by, so no binary data, lists, geo types or structured types. `Top` limits the result to
this many entities, the first ones in that order, e.g. the 10 orders with the highest freight or the newest 100 log
lines. If the service returns them in pages, the plugin loads pages until it has `Top` entities, at most up to the row
limit. Without `Top`, the result contains all matching entities.

Without `Order by`, the service chooses which entities `Top` returns. If `Top` gets a value while `Order by` is empty,
the editor therefore adds the time property, if one is selected, with `Desc`, so the newest entities come. Remove it to
let the service choose. `Top` counts the entities of all series together, so a series is missing if none of its
entities is among the first ones. If a service ignores `Top` and returns more entities, the panel shows the first ones
in the order of the service and a warning. The plugin adds the key properties as last order, see
[Stable order](#stable-order).

With the format `Auto` and a time property, the panel still shows the entities ordered by time, so time series and
alert rules keep working. The order then only decides which entities `Top` returns. To show a table in another order,
click the column title or use the transformation `Sort by`. Choosing `(None)` as time property also keeps the order of
the service, but the time range then no longer limits the entities. Both options are missing for `Count` and for
variables.

### Series
Select one or more properties in `Series by` to get one series per value, e.g. one line per room in a time series
panel. The values become labels of the series, entities without a value form the series `null`. Every property except
the time property can be used, also numbers like the ID of a sensor. Each combination of values is a series of its own,
so avoid properties with many different values. The field is available for the format `Auto` with a time property.

### Logs
Set the query option `Format` to `Logs` to show the result as log lines in Explore. `Log line` selects the text
property shown as log line, `Log level` the text property used as log level. Without a selection the first text
property becomes the log line. `Auto` shows the result as graph and table if it contains only numbers besides the time
property, otherwise as table.

### Count
Set the query option `Format` to `Count` to get the number of entities which match the filter conditions and the time
range, as a single value named `count`. The plugin requests it with `$count`, so the number is right even if the service
returns more entities than the row limit. Use it e.g. in stat panels or alert rules.

### Row limit of a query
The query option `Row limit` replaces the [row limit](#row-limit) of the data source for this query, also with a higher
value, e.g. for a table that needs more rows than the other panels. Without a value, the limit of the data source
applies, the field shows it as placeholder. The warning then names the query and the data source, otherwise only the
query. The option is missing for `Count`, which loads no pages, and for variables.

## Annotations and alerting

### Annotations
The data source can also be used for annotation queries. Select at least one property in addition to the time
property, otherwise Grafana finds no events.

### Alert rules
Alert rules work with the format `Auto` and with `Count`:

- **A value over time:** Select a time property and one numeric property, e.g. the temperature. Reduce the series to one
  value with an expression, e.g. `Last` or `Mean`, and compare it with a threshold. The plugin sorts the result by time,
  so `Last` is the latest value.
- **One alert per series:** Also select `Series by`, e.g. the room. The rule then evaluates each room on its own, and
  the room is available as label of the alert.
- **A number of entities:** Use the format `Count`, e.g. to count the errors of the last hour. Compare it directly with
  a threshold.

Keep in mind:
- Do not add text properties to `Select`, otherwise the rule fails with
  `input data must be a wide series but got type long`. Use them in `Series by` or in filter conditions instead.
- Select only one numeric property. Several values get the same labels, and Grafana rejects them.
- Dashboard variables are not replaced in alert rules. Enter fixed values in the filter conditions.
- The row limit of the query or the data source also applies to alert rules. `Count` is not affected.
  Add `Order by` on the time property with `Desc`, so the row limit leaves out the oldest entities and `Last` stays the
  latest value.
- Do not use `Top` together with `Series by`. `Top` counts the entities of all series together, and a series that is
  missing from the result resolves its alert. Narrow the time range instead.

## Troubleshooting

### Executed URL
The query inspector of a panel (`Inspect` / `Query`) shows the URL the plugin requested from the OData service, also if
the service rejected the query. The password and the values of additional parameters in the URL of the data source are
replaced by `xxxxx`, so add them again before you use the URL elsewhere.

### Common problems

| Message or symptom                                                        | Cause                                                                                                                                |
|---------------------------------------------------------------------------|--------------------------------------------------------------------------------------------------------------------------------------|
| `the service returned status code ..., check the credentials`             | The service rejected the credentials (`401` or `403`), check the settings in the section `Auth` or `OAuth2 client credentials`       |
| `the service returned status code 404, check the URL`                     | The URL of the data source is not the service root                                                                                   |
| `The service is available, but it uses OData ... while ... is configured` | The `OData version` does not match the service, select `Auto`                                                                        |
| `Failed to load metadata` in the query editor                             | The reason is shown below the title. The service has to return `$metadata` as XML                                                    |
| `the service returned XML or HTML, but only JSON is supported`            | Often a login page, because the credentials are missing. `Save & test` can succeed in this case                                      |
| `get failed with status code ...`                                         | The service rejected the query. Its error message follows, if there is one. Check the executed URL                                   |
| Entities are missing                                                      | The row limit left pages out, the panel shows a warning. Raise the `Row limit` of the query or data source, or narrow the query      |
| `... because the service links the next page to another host`             | The links to the next page use another host or scheme than the data source URL, e.g. behind a proxy                                  |
| No data                                                                   | Check the time range and whether the time property has values. Choose `(None)` as time property to test the query without time range |

### Debug log
Grafana logs every request of the plugin to the service with this setting in `grafana.ini`:

```ini
[log]
filters = plugin.dvelop-odata-datasource:debug
```

The log then contains the complete URLs, including the values of query parameters from the data source settings. Remove
them before you share the log.

## Related Links
* [Grafana](https://grafana.com) - the open source analytics & monitoring solution for many data sources
* [Build a Grafana data source plugin](https://grafana.com/tutorials/build-a-data-source-plugin/) - a tutorial that 
  explains how to develop your own data source plugin.
* [OData](https://www.odata.org) - the ISO/IEC approved, OASIS standard for building and using data-driven RESTful APIs

## Contributing
This project is maintained by d-velop but is looking for contributors. If you consider contributing to this project
please read [CONTRIBUTING](https://raw.githubusercontent.com/d-velop/grafana-odata-datasource/master/CONTRIBUTING.md)
and [DEVELOPING](https://raw.githubusercontent.com/d-velop/grafana-odata-datasource/master/DEVELOPING.md) for details on
how to get started.

## License
Please read [LICENSE](https://raw.githubusercontent.com/d-velop/grafana-odata-datasource/master/LICENSE) for licensing
information.
