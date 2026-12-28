# Start Developing
This plugin is a data source backend plugin. It uses [Grafana Plugin Tools](https://grafana.github.io/plugin-tools/) and
consists of both backend and frontend components.

## Prerequisites
For this project to work you need [Node.js](https://nodejs.org/en/) and [Go](https://go.dev) installed.

As with other Grafana data source plugin projects, [pnpm](https://pnpm.io/) is used for managing and building the
frontend and [Mage](https://magefile.org) for the backend.

Additionally, [Docker](https://www.docker.com/) is used to simplify plugin development and integration testing.

## Getting started

### Clone and build
Clone this repository into your local environment
```bash
git clone https://github.com/d-velop/grafana-odata-datasource.git
```

#### Backend
Backend code is located in the `pkg` folder

Build backend plugin binaries by running the mage build (`-v` stands for verbose output)
```bash
mage -v
```

#### Frontend
Frontend code is located in the `src` folder

Install dependencies
```bash
pnpm install
```

Build plugin in development mode
```bash
pnpm run dev
```

or build plugin in production mode
```bash
pnpm run build
```

### Using the OData test-server
If you don't have a full-fledged OData server at hand, you will find a test server based on
[Express](https://expressjs.com) and on the Core Data Services (CDS) of the
[SAP Cloud Application Programming Model](https://cap.cloud.sap/) in the [`test-server`](test-server) directory.

It can be started by using the command
```bash
cd test-server
pnpm run start
```

In addition, the test server is automatically built and started using Docker Compose (see below).

For more information see [test-server/README.md](test-server/README.md).

### Try and test using Docker Compose
The project includes a [`docker-compose.yaml`](docker-compose.yaml) file. With this, Grafana can be started quickly for
development purposes. The local project directory is automatically mounted to the Grafana plugin directory.

Additionally, to keep development uncomplicated, anonymous authorization is enabled in Grafana. The project also comes
with predefined data source configurations (using the aforementioned test-server) and test dashboards that allow changes
to be tried out and tested directly. See folder [`provisioning`](provisioning) for details.

To start, simply run the following command
```bash
pnpm run server
```
in the projects root directory. Afterwards you can open `http://localhost:3000` in your browser and begin using Grafana
with the preconfigured OData Data Source.

> Note: If you want to access a locally running OData Service Root make sure you use the correct hostname. You can use
> docker's special DNS name `host.docker.internal` which resolves to the internal IP address used by the docker host.

## Testing

Run all backend test by executing the following command:

```bash
mage test
```

The CI also runs the backend tests with the data race detector:

```bash
mage testRace
```

Run all frontend unit tests by executing the following command:

```bash
pnpm run test:ci
```

### Compatibility with Previous Releases

Existing dashboards and data sources have to work without any changes after an update of the plugin. The test
`pkg/plugin/release_compatibility_test.go` replays stored queries and settings and compares the requests and results
with those of release 1.2.1. The files are located in `pkg/plugin/testdata/compatibility`:

| File                       | Description                                                                       |
|----------------------------|-----------------------------------------------------------------------------------|
| `cases.json`               | Stored queries and settings as raw JSON together with the response of the service |
| `release-1.2.1.json`       | Requests and results recorded with release 1.2.1, must not be changed             |
| `changes-since-1.2.1.json` | Intended differences to release 1.2.1 with their reason and the new result        |

A failing test means that existing installations would behave differently. If this is intended, add the difference to
`changes-since-1.2.1.json` and describe it in the [CHANGELOG](CHANGELOG.md).

The test sorts the recorded results by time if the query has a time property. Release 1.2.1 kept the order of the
service, this is the only difference which is not listed per case.

New cases have to be recorded with the code of the release. Copy the test and `cases.json` to a checkout of the tag and
execute the following command there:

```bash
RECORD_COMPATIBILITY=/tmp/release-1.2.1.json go test -run TestCompatibilityWithRelease121 ./pkg/plugin/
```

The end-to-end test `tests/releaseCompatibility.spec.ts` uses the dashboard and the data sources of release 1.2.1. They
are stored as `release_1_2_1_*` in the folder [`provisioning`](provisioning) and must not be changed either.

### Integration Tests

Integration tests run against real OData endpoints to verify that filter expressions, metadata parsing, and response
handling work correctly across OData versions (V2, V3, V4). See [COMPATIBILITY.md](COMPATIBILITY.md) for the differences
between the versions and the peculiarities of the services.

| File                                    | Description                                                                               |
|-----------------------------------------|-------------------------------------------------------------------------------------------|
| `pkg/plugin/integration_test.go`        | Shared infrastructure: types, helpers, test runner                                        |
| `pkg/plugin/integration_public_test.go` | Public internet services (Northwind, OData.svc, Swiss Parliament, Dutch Parliament, USGS) |
| `pkg/plugin/integration_local_test.go`  | Local test server (V4 and V2 via OData V2 adapter)                                        |

All files need the build tag `integration`. The tests with public services additionally need the build tag `public`,
without it they are not compiled.

Each filter runs with the version of the service set explicitly and with `Auto`. The expected results depend on the data
of the public services, so a failing test can also be caused by changed data.

Paging is tested with entity sets that the services return in pages: `Orders` at Northwind with 200 entities per page
and `DeviceEvents` at the local test server with 100.

The V2 endpoint of the local test server also accepts filters in V4 syntax. Use the tests with strict mock services in
`pkg/plugin/compatibility_test.go` to verify the filter syntax.

#### Run all integration tests

Requires network access for the public services.

```bash
mage testIntegration
```

Or directly via `go test`:

```bash
go test -tags integration,public -v -timeout 120s -run TestIntegration ./pkg/plugin/...
```

#### Run only local tests

Local tests exercise the test server running at `localhost:4004`. Start it first:

```bash
cd test-server && pnpm start
```

Then run only the local integration tests:

```bash
go test -tags integration -v -timeout 60s -run TestIntegration ./pkg/plugin/...
```

If the server is not running, the local tests are skipped automatically with a hint on how to start it.

The CI runs the local tests against the test server on every pull request. The tests with public services have to be run
manually.
The CI builds without the tag `public`, so no test there calls a public service.

### Coverage

To evaluate the backend test coverage execute the following command:

```bash
mage coverage
```

The results are written to a `backend.html` file located in the [`./coverage`](./coverage) folder.

To evaluate the frontend test coverage execute the following command:

```bash
pnpm run test:ci --coverage
```

The CI runs both and fails if the coverage of statements drops below a minimum.
The backend minimum is `BACKEND_COVERAGE_MIN` in `.github/workflows/ci.yml`, the frontend minimum is `coverageThreshold`
in `jest.config.js`.
Raise the minimum in the same pull request when the coverage grows.

### Testing the `oauthPassThru` feature of the plugin

The plugin supports the `oauthPassThru` feature (Forward OAuth Identity), which allows Grafana to forward the user's
upstream OAuth identity to the data source. This enables the plugin to make requests on behalf of the user, useful for
scenarios where per-user access control is needed.

For more information about this feature, see [Forward OAuth identity for the logged-in user](https://grafana.com/developers/plugin-tools/how-to-guides/data-source-plugins/add-authentication-for-data-source-plugins#forward-oauth-identity-for-the-logged-in-user).

The project includes a [`docker-compose.withKeycloak.yaml`](docker-compose.withKeycloak.yaml) file for running the
plugin together with a [Keycloak](https://www.keycloak.org/) instance.

Keycloak is used here as an example identity provider implementing OAuth2 and OpenID Connect.

The [integration/keycloak](integration/keycloak) folder contains configuration files for Keycloak and Grafana:

- `realm.json`: Keycloak realm configuration for testing purposes.
- `grafana.ini`: Grafana configuration enabling OAuth integration.

You can use the following command as a shortcut to run the Docker Compose setup:
```bash
pnpm run server:withKeycloak
```

To enable integrated testing across containers and from the host system, add the following entry to your `/etc/hosts`:
```
127.0.0.1 dockerhost
```

This ensures that all services are reachable consistently:
* Grafana: http://dockerhost:3000
* Keycloak: http://dockerhost:8080
* Test server: http://dockerhost:4004

This is required for the authentication flow to work correctly, both from the browser on the host system and for
internal communication between services within the Docker network.

Keycloak is preconfigured for local development. The accounts below let you access the Keycloak Admin Console (`master`
realm) and sign in to Grafana (`grafana` realm). This makes it easy to exercise the full OAuth flow end-to-end and
confirm that Grafana forwards tokens to the mock server (access token in `Authorization`).

| Realm     | Username              | Password | Purpose                                                                         |
|-----------|-----------------------|----------|---------------------------------------------------------------------------------|
| `master`  | `admin`               | `admin`  | Access to the Keycloak Admin Console                                            |
| `grafana` | `user@test.localhost` | `user`   | Sign in to Grafana (end-user login; tokens can be forwarded to the mock server) |

For more information see: [test-server/README.md](test-server/README.md).

> Note: To test the feature within Grafana, you can use the provisioned datasource `OData-Mock`, which has the feature
> enabled. See [datasources.yml](provisioning/datasources/datasources.yml) for details.

### E2E tests for Forward OAuth Identity

The OAuth flow is covered by a separate Playwright suite in [integration/keycloak/tests](integration/keycloak/tests).
The CI runs it with a single Grafana version, the default of the Docker Compose setup. Run it locally against the Keycloak
setup:

```bash
pnpm run build
mage -v
pnpm run server:withKeycloak
pnpm run e2e:keycloak
```

The suite signs in to Grafana via Keycloak and checks that the `OData-Mock` data source works with the forwarded token.
As a counter-check it verifies that `OData-Mock` rejects requests from a local Grafana login without a Keycloak token.
It also creates data sources with OAuth2 client credentials of the client `odata-client-credentials`, whose secret
`1fakeClientCredentialsSecret0000` is part of `realm.json`, and checks them with a correct and a wrong secret.

The tests also send requests outside of the browser, so the `/etc/hosts` entry described above is required for this suite.
Keycloak needs port `8080` on the host to be free.

### Screenshots
The screenshots in the README and in the plugin catalog are generated. The script follows the example in the section
`Getting started` of the README with the public Northwind service, so it fails if the example does not work anymore:

```bash
pnpm run build
mage -v
GRAFANA_VERSION=13.4.0 pnpm run server
pnpm run screenshots
```

It writes `DataSource.png` and `QueryEditor.png` to [`src/img`](src/img) and needs network access. Set `GRAFANA_URL` if
Grafana does not run at `http://localhost:3000`. It is not part of the CI pipeline.

## Update create-plugin versions
To update the plugin to use a newer version of the `create-plugin` tool, follow the instructions here:
<https://grafana.com/developers/plugin-tools/migration-guides/update-create-plugin-versions>.

The source code of the `create-plugin` tool can be found here:
<https://github.com/grafana/plugin-tools/tree/main/packages/create-plugin>.
