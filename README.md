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
This is a Grafana data source for showing data from OData V2, V3 and V4 compliant data sources. The plugin currently
only supports XML format for metadata (`$metadata`) and JSON format for payload data.

It was originally developed for internal purposes and is now made available to the open source community.

## Getting started
Open Grafana and go to Configuration / Data Sources. Click `Add data source` button.

Enter `OData` into the filter input field and select the OData Data Source.

![Add Data Source](https://raw.githubusercontent.com/d-velop/grafana-odata-datasource/master/src/img/AddDataSource.png)

Provide the URL of your OData Service Root and click `Save & test` to test the connection.

The `OData version` setting defines how the plugin communicates with the service. `Auto` is the default and detects the
version from the responses of the service. The result is shown after clicking `Save & test`. If the detection does not
work for your service, select `V2`, `V3` or `V4` explicitly.

The `URL space encoding` setting can be used to specify the encoding of spaces in URLs. `Percent` uses `%20` (see RFC
3986), while `Plus` uses `+` (used in form data). E.g. `$filter=value%20EQ%201` vs. `$filter=value+EQ+1`.

Add other connection settings, such as auth settings, as necessary.

Cookies listed in `Allowed cookies` are forwarded to the OData service.
As with `Forward OAuth Identity`, the requests then also carry the headers Grafana passes to the plugin,
e.g. `X-Grafana-Id` and `X-Dashboard-Uid`.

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

To use the data source, create a new query and select the newly created OData data source.

![CreateQuery.png](https://raw.githubusercontent.com/d-velop/grafana-odata-datasource/master/src/img/CreateQuery.png)

Choose an entity set, an appropriate time property, and the metric you want to view.
Now you should be able to see data for the selected time frame.

### Time properties in OData V2 and V3
Values of type `Edm.DateTime` do not contain a time zone, the plugin interprets them as UTC by default. If your service
stores local times in such properties, select its time zone in the data source setting `Time zone of Edm.DateTime`. The
setting applies to the displayed values and to the time range of the dashboard. Filter values which are entered without
a time zone are sent unchanged.

### Apostrophes in text filters
OData requires apostrophes in text values to be doubled. The plugin does this for filter values of text properties,
e.g. `B's Beverages` becomes `B''s Beverages`. Values with an even number of apostrophes are sent unchanged, so values
with doubled apostrophes keep working. Values of dashboard variables are always doubled. Insert a variable with
`${variable:raw}` if its values already contain doubled apostrophes.

### Series
Select one or more properties in `Series by` to get one series per value, e.g. one line per room in a time series
panel. The values become labels of the series, entities without a value form the series `null`. Every property except
the time property can be used, also numbers like the ID of a sensor. Each combination of values is a series of its own,
so avoid properties with many different values. The field is available for the format `Auto` with a time property.

Alert rules evaluate each series on its own. They need a query with a single numeric property in `Select` and without
text properties there.

### Logs
Set the query option `Format` to `Logs` to show the result as log lines in Explore. `Log line` selects the text
property shown as log line, `Log level` the text property used as log level. Without a selection the first text
property becomes the log line. `Auto` shows the result as graph and table if it contains only numbers besides the time
property, otherwise as table.

### Count
Set the query option `Format` to `Count` to get the number of entities which match the filter conditions and the time
range, as a single value named `count`. The plugin requests it with `$count`, so the number is right even if the service
returns only the first page of entities. Use it e.g. in stat panels or alert rules.

### Annotations
The data source can also be used for annotation queries. Select at least one property in addition to the time
property, otherwise Grafana finds no events.

### Executed URL
The query inspector of a panel (`Inspect` / `Query`) shows the URL the plugin requested from the OData service, also if
the service rejected the query. The password and the values of additional parameters in the URL of the data source are
replaced by `xxxxx`, so add them again before you use the URL elsewhere.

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
