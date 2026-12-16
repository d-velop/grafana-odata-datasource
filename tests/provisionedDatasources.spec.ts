import { expect, test } from '@grafana/plugin-e2e';

for (const { name, version } of [
  { name: 'OData-Test', version: 'V4' },
  { name: 'OData-Test-V2', version: 'V2/V3' },
  { name: 'OData-Mock' },
]) {
  test(`health check of provisioned data source ${name} should succeed`, async ({
    gotoDataSourceConfigPage,
    readProvisionedDataSource,
  }) => {
    const ds = await readProvisionedDataSource({ fileName: 'datasources.yml', name });
    const configPage = await gotoDataSourceConfigPage(ds.uid);
    await expect(configPage.saveAndTest()).toBeOK();
    if (version) {
      await expect(configPage).toHaveAlert('success', { hasText: `Detected OData version: ${version}.` });
    }
  });
}
