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

To use the data source, create a new query and select the newly created OData data source.

![CreateQuery.png](https://raw.githubusercontent.com/d-velop/grafana-odata-datasource/master/src/img/CreateQuery.png)

Choose an entity set, an appropriate time property, and the metric you want to view.
Now you should be able to see data for the selected time frame.

### Time properties in OData V2 and V3
Values of type `Edm.DateTime` do not contain a time zone, the plugin interprets them as UTC by default. If your service
stores local times in such properties, select its time zone in the data source setting `Time zone of Edm.DateTime`. The
setting applies to the displayed values and to the time range of the dashboard. Filter values which are entered without
a time zone are sent unchanged.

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
