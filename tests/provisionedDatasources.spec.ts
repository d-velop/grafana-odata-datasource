import { expect, test } from '@grafana/plugin-e2e';

for (const name of ['OData-Test', 'OData-Test-V2', 'OData-Mock']) {
  test(`health check of provisioned data source ${name} should succeed`, async ({
    gotoDataSourceConfigPage,
    readProvisionedDataSource,
  }) => {
    const ds = await readProvisionedDataSource({ fileName: 'datasources.yml', name });
    const configPage = await gotoDataSourceConfigPage(ds.uid);
    await expect(configPage.saveAndTest()).toBeOK();
  });
}

for (const { name, version } of [
  { name: 'OData-Test', version: 'V4' },
  { name: 'OData-Test-V2', version: 'V2/V3' },
]) {
  test(`health check of provisioned data source ${name} should report OData ${version}`, async ({
    gotoDataSourceConfigPage,
    readProvisionedDataSource,
  }) => {
    const ds = await readProvisionedDataSource({ fileName: 'datasources.yml', name });
    const configPage = await gotoDataSourceConfigPage(ds.uid);
    await configPage.saveAndTest();
    await expect(configPage).toHaveAlert('success', { hasText: `Detected OData version: ${version}.` });
  });
}
