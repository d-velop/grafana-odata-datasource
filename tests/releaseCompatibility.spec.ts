import { expect, test } from '@grafana/plugin-e2e';
import { ODataOptions } from '../src/types';

const datasourcesFile = 'release_1_2_1_datasources.yml';

test('dashboard of release 1.2.1 should render all panels without errors', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
}) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'release_1_2_1_dashboard.json' });
  const dashboardPage = await gotoDashboardPage(dashboard);
  await dashboardPage.waitForPanelsQueriesToComplete({ scrollAll: true });

  await expect(dashboardPage).toHavePanelErrors(0);
  for (const title of ['Temperatures table', 'Temperatures table (mocked)']) {
    await expect(dashboardPage.getPanelByTitle(title).data.first()).toBeVisible();
  }
});

for (const name of ['OData-Release-1.2.1-Test', 'OData-Release-1.2.1-Mock']) {
  test(`saving the data source ${name} should not change its settings`, async ({
    gotoDataSourceConfigPage,
    readProvisionedDataSource,
    page,
  }) => {
    const ds = await readProvisionedDataSource<ODataOptions>({ fileName: datasourcesFile, name });
    const configPage = await gotoDataSourceConfigPage(ds.uid);

    await expect(configPage.saveAndTest()).toBeOK();

    const response = await page.request.get(`/api/datasources/uid/${ds.uid}`);
    const { url, jsonData } = await response.json();
    expect({ url, jsonData }).toEqual({ url: ds.url, jsonData: ds.jsonData });
  });
}
