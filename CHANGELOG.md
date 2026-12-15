# Change Log

## Unreleased

### Features
- [#1](https://github.com/d-velop/grafana-odata-datasource/issues/1): Request access tokens with OAuth2 client
  credentials, e.g. from Azure AD or Keycloak

### Breaking Changes
- Requires Grafana 12.4 or later, the oldest version that still receives security fixes from Grafana Labs

### Bug Fixes
- Forward the cookies listed in `Allowed cookies` to the OData service also without `Forward OAuth Identity`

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
