import { expect, test } from '@grafana/plugin-e2e';
import { ODataOptions } from "../src/types";

test('smoke: should render config editor', async ({ createDataSourceConfigPage, readProvisionedDataSource, page }) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  await createDataSourceConfigPage({ type: ds.type });
  await expect(page.getByPlaceholder('http://localhost:5000/odata')).toBeVisible()
});

test('"Save & test" should be successful when configuration is valid', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource<ODataOptions>({ fileName: 'datasources.yml' });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  await page.getByPlaceholder('http://localhost:5000/odata').fill('http://test-server:4004/odata/v4/test');
  await expect(configPage.saveAndTest()).toBeOK();
});

test('"Save & test" should fail when configuration is invalid', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource<ODataOptions>({ fileName: 'datasources.yml' });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  await page.getByPlaceholder('http://localhost:5000/odata').fill('');
  await expect(configPage.saveAndTest()).not.toBeOK();
  await expect(configPage).toHaveAlert('error', { hasText: 'Health check failed' });
});

test('"Save & test" should hint at the URL when the service is not found', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource<ODataOptions>({ fileName: 'datasources.yml' });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  await page.getByPlaceholder('http://localhost:5000/odata').fill('http://test-server:4004/odata/v4/missing');
  await expect(configPage.saveAndTest()).not.toBeOK();
  await expect(configPage).toHaveAlert('error', { hasText: 'the service returned status code 404, check the URL' });
});

test('should use automatic version detection by default', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource<ODataOptions>({ fileName: 'datasources.yml' });
  await createDataSourceConfigPage({ type: ds.type });
  await expect(page.locator('.gf-form-group').filter({ has: page.getByRole('combobox', { name: 'OData version' }) })).toContainText('Auto');
});

test('should report a configured version which does not match the service', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  selectors,
  page,
}) => {
  const ds = await readProvisionedDataSource<ODataOptions>({ fileName: 'datasources.yml' });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  await page.getByPlaceholder('http://localhost:5000/odata').fill('http://test-server:4004/odata/v2/test');
  await page.getByRole('combobox', { name: 'OData version' }).focus();
  await page.keyboard.press('ArrowDown');
  await configPage.getByGrafanaSelector(selectors.components.Select.option).getByText('V4', { exact: true }).click();
  await expect(configPage.saveAndTest()).toBeOK();
  await expect(configPage).toHaveAlert('success', { hasText: 'it uses OData V2/V3 while V4 is configured' });
});

test('should keep the selected time zone of Edm.DateTime', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource<ODataOptions>({ fileName: 'datasources.yml' });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  await page.getByPlaceholder('http://localhost:5000/odata').fill('http://test-server:4004/odata/v2/test');
  const settings = page.locator('.gf-form-group').filter({ has: page.locator('#config-date-time-timezone') });
  await expect(settings).toContainText('Coordinated Universal Time');
  await page.locator('#config-date-time-timezone').focus();
  await page.keyboard.type('Europe/Zurich');
  await page.keyboard.press('Enter');
  await expect(configPage.saveAndTest()).toBeOK();
  await page.reload();
  await expect(settings).toContainText('Zurich');
});

test('"Save & test" should report a failing token request of OAuth2 client credentials', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource<ODataOptions>({ fileName: 'datasources.yml' });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  await page.getByPlaceholder('http://localhost:5000/odata').fill('http://test-server:4004/odata/v4/test');
  await page.locator('label[for="oauth2-client-credentials"]').first().click();
  await page.getByRole('textbox', { name: 'Token URL' }).fill('http://test-server:4004/no-token-endpoint');
  await page.getByRole('textbox', { name: 'Client ID' }).fill('grafana');
  await page.locator('#oauth2-client-secret').fill('secret');
  await expect(configPage.saveAndTest()).not.toBeOK();
  await expect(configPage).toHaveAlert('error', { hasText: 'cannot fetch token' });
});
