import { expect, PanelEditPage, test } from '@grafana/plugin-e2e';
import { Locator, Page } from '@playwright/test';

const dataSourceName = 'Northwind';
const serviceUrl = 'https://services.odata.org/V4/Northwind/Northwind.svc';
const margin = 7;

test.use({ deviceScaleFactor: 1.5, userPreferences: { theme: 'dark', timezone: 'utc', language: 'en-US' } });

test.beforeEach(({ page }) =>
  page.addInitScript(() => localStorage.setItem('grafana.navigation.docked', 'false'))
);

async function saveScreenshot(page: Page, fileName: string, ...corners: Locator[]) {
  const boxes = await Promise.all(corners.map(async (corner) => (await corner.boundingBox())!));
  const x = Math.min(...boxes.map((box) => box.x)) - margin;
  const y = Math.min(...boxes.map((box) => box.y)) - margin;
  const width = Math.max(...boxes.map((box) => box.x + box.width)) + margin - x;
  const height = Math.max(...boxes.map((box) => box.y + box.height)) + margin - y;
  await page.screenshot({ path: `src/img/${fileName}`, clip: { x, y, width, height } });
}

async function choose(page: Page, panelEditPage: PanelEditPage, select: string, option: string) {
  await panelEditPage.getQueryEditorRow('A').getByRole('combobox', { name: select, exact: true }).focus();
  await page.keyboard.press('ArrowDown');
  await page.getByRole('option', { name: option, exact: true }).click();
}

test('example of the README', async ({ createDataSourceConfigPage, dashboardPage, page }) => {
  await test.step('data source', async () => {
    await page.setViewportSize({ width: 1100, height: 1640 });
    const configPage = await createDataSourceConfigPage({ type: 'dvelop-odata-datasource', name: dataSourceName });
    await page.getByPlaceholder('http://localhost:5000/odata').fill(serviceUrl);
    await expect(configPage.saveAndTest()).toBeOK();
    const result = page.getByText('Data Source is working as expected. Detected OData version: V4.');
    await expect(result).toBeVisible();

    await saveScreenshot(
      page,
      'DataSource.png',
      page.getByRole('heading', { name: dataSourceName }),
      page.getByRole('button', { name: 'Save & test' }),
      configPage.getByGrafanaSelector(configPage.ctx.selectors.pages.DataSource.alert)
    );
  });

  await test.step('query editor', async () => {
    await page.setViewportSize({ width: 1600, height: 980 });
    await dashboardPage.goto();
    const panelEditPage = await dashboardPage.addPanel();
    await panelEditPage.datasource.set(dataSourceName);
    await panelEditPage.timeRange.set({ from: '1996-07-01 00:00:00', to: '1996-12-31 23:59:59' });
    await panelEditPage.setVisualization('Time series');
    await panelEditPage.setPanelTitle('Freight by shipping company');
    await choose(page, panelEditPage, 'Entity set', 'Orders');
    await choose(page, panelEditPage, 'Time property', 'OrderDate');
    const row = panelEditPage.getQueryEditorRow('A');
    await row.getByRole('button', { name: '+ Select' }).click();
    await choose(page, panelEditPage, 'Select property', 'Freight');
    await choose(page, panelEditPage, 'Series by', 'ShipVia');
    await page.keyboard.press('Escape');
    await row.getByRole('combobox', { name: 'Series by', exact: true }).blur();
    for (const company of [1, 2, 3]) {
      await expect(panelEditPage.panel.locator.getByText(`Freight ${company}`, { exact: true })).toBeVisible();
    }
    await page.mouse.move(0, 0);
    await page.waitForLoadState('networkidle');

    await saveScreenshot(page, 'QueryEditor.png', panelEditPage.panel.locator, row);
  });
});
