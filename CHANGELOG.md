# Change Log

## [1.3.0] Unreleased

### Features
- Support for OData V2 and V3 services in addition to V4
- New data source setting `OData version`. The default `Auto` detects the version from the responses of the service,
  existing data sources use it without any changes to their configuration. Select `V4` to keep the filter syntax of
  previous releases
- New data source setting `Time zone of Edm.DateTime` for OData V2 and V3 services which store local times
- `Save & test` reports the detected OData version and warns if the configured version does not match the service
- Properties of type `Edm.DateTime` and `Edm.Date` can be used as time property
- Services which return JSON only if `$format=json` is set are supported
- Entity sets, properties and operators can be searched in the query editor
- Show a warning if incomplete filter conditions are ignored or if a response does not contain a list of entities
- Show the error message of the OData service if a query fails
- [#1](https://github.com/d-velop/grafana-odata-datasource/issues/1): Request access tokens with OAuth2 client
  credentials, e.g. from Azure AD or Keycloak
- New query option `Format`. `Logs` shows the result as log lines in Explore, the properties for the log line and the
  log level can be selected
- Explore shows results with only numbers besides the time property as graph and table instead of only as table
- New value `Count` of the query option `Format`. It returns the number of entities matching the filter conditions and
  the time range, also if the service returns only the first page of entities, e.g. for stat panels and alert rules
- New query option `Series by`. It returns one series per value of the selected properties, e.g. one line per room in a
  time series panel or one alert per room
- [#111](https://github.com/d-velop/grafana-odata-datasource/issues/111): Dashboard variables of the type `Query` get
  their values from the service. The shown text can differ from the value, e.g. the name and the ID of a room
- Filter conditions support variables with several values. `All` removes the filter condition
- Ad hoc filters apply to every panel whose entity set has the property. `=|` and `!=|` accept several values, `=~` and
  `!~` use the function `matchesPattern` of OData 4.01
- The query inspector shows the URL requested from the OData service, also if the query failed. The password and the
  values of additional parameters in the URL of the data source are hidden
- [#480](https://github.com/d-velop/grafana-odata-datasource/issues/480),
  [#535](https://github.com/d-velop/grafana-odata-datasource/issues/535): Load the further pages a service links to, up
  to the new data source setting `Row limit` of 10000 rows by default. A warning shows if the limit leaves pages out
  A query can set its own `Row limit`, also above the one of the data source
- New query options `Order by` and `Top`. They sort the entities on the service and limit their number, e.g. to the
  newest 100 log lines
- New data source setting `Stable order`, on by default. It adds the key properties to `Order by`, so that pages and
  `Top` return every entity exactly once

### Breaking Changes
- Requires Grafana 12.4 or later, the oldest version that still receives security fixes from Grafana Labs

### Bug Fixes
- [#68](https://github.com/d-velop/grafana-odata-datasource/issues/68): Handle the special number values `INF`, `-INF`
  and `NaN`
- Show values of type `Edm.Date`, which have been empty before
- Return values of type `Edm.DateTime` as time instead of text. They are interpreted as UTC unless another time zone is
  configured
- Show times before 1677-09-21 and after 2262-04-11 as empty values instead of a wrong date, e.g. `9999-12-31`. Grafana
  cannot transfer them
- Support numbers which are returned as strings, e.g. `Edm.Int64` and `Edm.Decimal`
- Skip incomplete properties and filter conditions instead of sending invalid queries
- Forward the cookies listed in `Allowed cookies` to the OData service also without `Forward OAuth Identity`
- Keep template variables in filter values after the panel menu was opened, so that changing a variable queries its new value and saving the dashboard keeps the variable
- Show the query editor when the data source is selected for annotations
- Wrap the fields of the query editor in narrow windows instead of cutting them off
- Sort the result by time if a time property is selected. Alert rules and panels which use the last value picked the last
  entity returned by the service, which is not necessarily the latest one. Tables now start with the earliest entity
  unless the panel defines another order
- Show the reason in the query editor if the metadata of the service cannot be loaded
- `Save & test` hints at the credentials or the URL depending on the status code of the service
- Hide the password and the values of additional parameters of the data source URL in the error message if the service
  cannot be reached
- Clear the selected entity set, property or operator in the query editor with the Delete or Backspace key
- Escape apostrophes in text filter values. A value like `B's Beverages` caused an error before, values with doubled
  apostrophes like `B''s Beverages` keep working. Values of dashboard variables are always escaped, so variable values
  which already contain doubled apostrophes find nothing anymore. Insert them with `${variable:raw}` instead

## [1.2.1] 2026-03-04

### Bug Fixes
- Replace `panic` in `mapNumber` with proper error handling
- Close response body in `CheckHealth` to prevent resource leak
- Handle errors from `ds.im.Get()` in `getClientInstance`
- Handle errors from `url.ParseQuery()` in `buildQueryUrl`

## [1.2.0] 2026-02-28

### Features
- [#1](https://github.com/d-velop/grafana-odata-datasource/issues/1): Add 'Forward OAuth Identity' support

## [1.1.1] 2025-04-17

### Features
- Updated to go version `1.24`
- Updated to Grafana `11.6`

## [1.1.0] 2024-03-14

### Features
- [#2](https://github.com/d-velop/grafana-odata-datasource/issues/2): Made time property optional
- Updated to go version `1.21`
- Updated to Grafana `10.2`
- Configurable space encoding (`%20`or `+`)

## [1.0.0] 2023-05-12

### Features
- Initial revision
