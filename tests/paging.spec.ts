import { expect, test, PanelEditPage } from '@grafana/plugin-e2e';
import { Page } from '@playwright/test';
import { DataFrameJSON } from '@grafana/data';

async function choose(page: Page, panelEditPage: PanelEditPage, select: string, option: string) {
  const combobox = panelEditPage.getQueryEditorRow('A').getByRole('combobox', { name: select, exact: true });
  const item = page.getByRole('option', { name: option, exact: true });
  await expect(async () => {
    await combobox.focus({ timeout: 2_000 });
    await page.keyboard.press('ArrowDown');
    await expect(item).toBeVisible({ timeout: 2_000 });
  }).toPass();
  await item.click();
}

async function queryLevelsOfDeviceEvents(page: Page, panelEditPage: PanelEditPage, dataSource: string) {
  await panelEditPage.datasource.set(dataSource);
  await choose(page, panelEditPage, 'Entity set', 'DeviceEvents');
  await panelEditPage.getQueryEditorRow('A').getByRole('button', { name: '+ Select' }).click();
  const response = page.waitForResponse(
    (res) => res.url().includes('/api/ds/query') && (res.request().postData() ?? '').includes('"name":"level"')
  );
  await choose(page, panelEditPage, 'Select property', 'level');
  const frame: DataFrameJSON = (await (await response).json()).results.A.frames[0];
  return frame;
}

async function expectWarning(page: Page, panelEditPage: PanelEditPage, warning: string) {
  await panelEditPage
    .getQueryEditorRow('A')
    .getByText(/^1( warning)?$/)
    .hover();
  await expect(page.getByRole('tooltip')).toContainText(warning);
}

for (const name of ['OData-Test', 'OData-Test-V2']) {
  test(`should load every page of the service with ${name}`, async ({
    panelEditPage,
    readProvisionedDataSource,
    page,
  }) => {
    const ds = await readProvisionedDataSource({ fileName: 'datasources.yml', name });

    const frame = await queryLevelsOfDeviceEvents(page, panelEditPage, ds.name);

    expect(frame.data!.values[0]).toHaveLength(300);
    expect(frame.schema!.meta?.notices).toBeUndefined();
  });
}

test('should warn when the row limit of the data source leaves pages out', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  dashboardPage,
  page,
}) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  await page.getByPlaceholder('http://localhost:5000/odata').fill('http://test-server:4004/odata/v4/test');
  await page.getByRole('spinbutton', { name: 'Row limit' }).fill('150');
  await expect(configPage.saveAndTest()).toBeOK();
  await page.reload();
  await expect(page.getByRole('spinbutton', { name: 'Row limit' })).toHaveValue('150');
  await dashboardPage.goto();
  const panelEditPage = await dashboardPage.addPanel();

  const frame = await queryLevelsOfDeviceEvents(page, panelEditPage, configPage.datasource.name);

  expect(frame.data!.values[0]).toHaveLength(200);
  await expectWarning(
    page,
    panelEditPage,
    'Only the first 200 rows were loaded. Narrow the time range or the filters, or raise the row limit of the query or the data source.'
  );
});

test('should warn when the row limit of the query leaves pages out', async ({
  panelEditPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml', name: 'OData-Test' });
  await queryLevelsOfDeviceEvents(page, panelEditPage, ds.name);
  const rowLimit = panelEditPage.getQueryEditorRow('A').getByRole('spinbutton', { name: 'Row limit' });
  await expect(rowLimit).toHaveAttribute('placeholder', '10000');
  const response = page.waitForResponse(
    (res) => res.url().includes('/api/ds/query') && (res.request().postData() ?? '').includes('"rowLimit":150')
  );

  await rowLimit.fill('150');
  await rowLimit.blur();

  const frame: DataFrameJSON = (await (await response).json()).results.A.frames[0];
  expect(frame.data!.values[0]).toHaveLength(200);
  await expectWarning(
    page,
    panelEditPage,
    'Only the first 200 rows were loaded. Narrow the time range or the filters, or raise the row limit of the query.'
  );
});
