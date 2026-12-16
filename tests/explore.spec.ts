import { expect, test, ExplorePage } from '@grafana/plugin-e2e';
import { Page } from '@playwright/test';

async function choose(page: Page, explorePage: ExplorePage, select: string, option: string) {
  await explorePage.getQueryEditorRow('A').getByRole('combobox', { name: select, exact: true }).focus();
  await page.keyboard.press('ArrowDown');
  await page.getByRole('option', { name: option, exact: true }).click();
}

function queryResponseContaining(page: Page, text: string) {
  return page.waitForResponse(
    (res) => res.url().includes('/api/ds/query') && (res.request().postData() ?? '').includes(text)
  );
}

test.beforeEach(async ({ explorePage, readProvisionedDataSource }) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml', name: 'OData-Test' });
  await explorePage.datasource.set(ds.name);
});

test('should show numeric time series as graph', async ({ explorePage, page }) => {
  await explorePage.timeRange.set({ from: 'now-24h', to: 'now' });
  await choose(page, explorePage, 'Entity set', 'Temperatures');
  await choose(page, explorePage, 'Time property', 'time');
  await explorePage.getQueryEditorRow('A').getByRole('button', { name: '+ Select' }).click();
  const response = queryResponseContaining(page, '"name":"value1"');
  await choose(page, explorePage, 'Select property', 'value1');

  await expect(response).toBeOK();
  await expect(explorePage.timeSeriesPanel.locator).toBeVisible();
});

test('should show log lines with format logs', async ({ explorePage, page, selectors }) => {
  await explorePage.timeRange.set({ from: '2023-12-31 00:00:00', to: '2024-01-02 00:00:00' });
  await choose(page, explorePage, 'Entity set', 'TestPrimitives');
  await choose(page, explorePage, 'Time property', 'dateTimeOffset');
  await explorePage.getQueryEditorRow('A').getByRole('radio', { name: 'Logs' }).check();
  const response = queryResponseContaining(page, '"logLineProperty":{"name":"string"');
  await choose(page, explorePage, 'Log line', 'string');

  await expect(response).toBeOK();
  const logs = explorePage.getByGrafanaSelector(selectors.components.Panels.Panel.title('Logs'));
  await expect(logs).toContainText(/item-\d{3}/);
});
