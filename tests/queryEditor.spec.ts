import { expect, test, PanelEditPage } from '@grafana/plugin-e2e';
import { Page } from '@playwright/test';
import { roomLabels, seriesLabelsOf } from './frames';

async function openSelect(page: Page, panelEditPage: PanelEditPage, select: string) {
  await panelEditPage.getQueryEditorRow('A').getByRole('combobox', { name: select, exact: true }).focus();
  await page.keyboard.press('ArrowDown');
}

function queryResponseContaining(page: Page, text: string) {
  return page.waitForResponse(
    (res) => res.url().includes('/api/ds/query') && (res.request().postData() ?? '').includes(text)
  );
}

async function choose(page: Page, panelEditPage: PanelEditPage, select: string, option: string) {
  await openSelect(page, panelEditPage, select);
  await page.getByRole('option', { name: option, exact: true }).click();
}

for (const name of ['OData-Test', 'OData-Test-V2']) {
  test.describe(name, () => {
    test.beforeEach(async ({ panelEditPage, readProvisionedDataSource, selectors }) => {
      const ds = await readProvisionedDataSource({ fileName: 'datasources.yml', name });
      await panelEditPage.datasource.set(ds.name);
      const tableItem = panelEditPage.getByGrafanaSelector(selectors.components.PluginVisualization.item('Table'));
      if (await tableItem.isVisible()) {
        await tableItem.click();
      } else {
        await panelEditPage.setVisualization('Table');
      }
    });

    test('should list entity sets from service metadata', async ({ panelEditPage, page }) => {
      await openSelect(page, panelEditPage, 'Entity set');
      await expect(page.getByRole('option', { name: 'Temperatures', exact: true })).toBeVisible();
      await expect(page.getByRole('option', { name: 'Rooms', exact: true })).toBeVisible();
    });

    test('should narrow entity sets by typed text', async ({ panelEditPage, page }) => {
      await openSelect(page, panelEditPage, 'Entity set');
      await page.keyboard.type('Roo');
      await expect(page.getByRole('option', { name: 'Rooms', exact: true })).toBeVisible();
      await expect(page.getByRole('option', { name: 'Temperatures', exact: true })).toHaveCount(0);
    });

    test('should query entity set filtered by property', async ({ panelEditPage, page }) => {
      const row = panelEditPage.getQueryEditorRow('A');
      await choose(page, panelEditPage, 'Entity set', 'Rooms');
      await row.getByRole('button', { name: '+ Select' }).click();
      await choose(page, panelEditPage, 'Select property', 'name');
      await row.getByRole('button', { name: '+ Filter condition' }).click();
      await choose(page, panelEditPage, 'Filter property', 'name');
      await choose(page, panelEditPage, 'Filter operator', 'eq');
      const response = queryResponseContaining(page, 'Kitchen');
      await row.getByRole('textbox', { name: 'Filter value' }).fill('Kitchen');
      await row.getByRole('textbox', { name: 'Filter value' }).blur();

      await expect(response).toBeOK();
      await expect(panelEditPage.panel.data).toHaveText(['Kitchen']);
    });

    test('should return the first entities in the chosen order', async ({ panelEditPage, page }) => {
      const row = panelEditPage.getQueryEditorRow('A');
      await choose(page, panelEditPage, 'Entity set', 'Rooms');
      await row.getByRole('button', { name: '+ Select' }).click();
      await choose(page, panelEditPage, 'Select property', 'name');
      await row.getByRole('button', { name: '+ Order by' }).click();
      await choose(page, panelEditPage, 'Order by property', 'name');
      await row.getByRole('radio', { name: 'Desc' }).check();
      const response = queryResponseContaining(page, '"top":2');
      await row.getByRole('spinbutton', { name: 'Top' }).fill('2');
      await row.getByRole('spinbutton', { name: 'Top' }).blur();

      await expect(response).toBeOK();
      await expect(panelEditPage.panel.data).toHaveText(['Living room', 'Kitchen']);
    });

    test('should add the key properties to the order', async ({ panelEditPage, page }) => {
      const row = panelEditPage.getQueryEditorRow('A');
      await choose(page, panelEditPage, 'Entity set', 'Rooms');
      await row.getByRole('button', { name: '+ Select' }).click();
      await choose(page, panelEditPage, 'Select property', 'name');
      await row.getByRole('button', { name: '+ Order by' }).click();
      const response = queryResponseContaining(page, '"orderBy":[{"property":{"name":"name"');
      await choose(page, panelEditPage, 'Order by property', 'name');

      const body = await (await response).json();
      const executedUrl = decodeURIComponent(body.results.A.frames[0].schema.meta.executedQueryString);
      expect(executedUrl).toContain('$orderby=name asc,id asc');
    });

    test('should query text filter value with apostrophe', async ({ panelEditPage, page }) => {
      const row = panelEditPage.getQueryEditorRow('A');
      await choose(page, panelEditPage, 'Entity set', 'Rooms');
      await row.getByRole('button', { name: '+ Select' }).click();
      await choose(page, panelEditPage, 'Select property', 'name');
      await row.getByRole('button', { name: '+ Filter condition' }).click();
      await choose(page, panelEditPage, 'Filter property', 'name');
      await choose(page, panelEditPage, 'Filter operator', 'eq');
      const response = queryResponseContaining(page, "Children's room");
      await row.getByRole('textbox', { name: 'Filter value' }).fill("Children's room");
      await row.getByRole('textbox', { name: 'Filter value' }).blur();

      await expect(response).toBeOK();
      await expect(panelEditPage.panel.data).toHaveText(["Children's room"]);
    });

    test('should count entities matching the filter', async ({ panelEditPage, page }) => {
      const row = panelEditPage.getQueryEditorRow('A');
      await choose(page, panelEditPage, 'Entity set', 'Rooms');
      await row.getByRole('button', { name: '+ Filter condition' }).click();
      await choose(page, panelEditPage, 'Filter property', 'name');
      await choose(page, panelEditPage, 'Filter operator', 'eq');
      await row.getByRole('textbox', { name: 'Filter value' }).fill('Kitchen');
      await row.getByRole('textbox', { name: 'Filter value' }).blur();
      const response = queryResponseContaining(page, '"format":"Count"');
      await row.getByRole('radio', { name: 'Count' }).check();

      await expect(response).toBeOK();
      await expect(row.getByRole('button', { name: '+ Select' })).toHaveCount(0);
      await expect(panelEditPage.panel.data).toHaveText(['1']);
    });

    test('should warn about ignored incomplete filter condition', async ({ panelEditPage, page }) => {
      const row = panelEditPage.getQueryEditorRow('A');
      await choose(page, panelEditPage, 'Entity set', 'Rooms');
      await row.getByRole('button', { name: '+ Select' }).click();
      await choose(page, panelEditPage, 'Select property', 'name');
      await row.getByRole('button', { name: '+ Filter condition' }).click();
      const response = queryResponseContaining(page, '"operator":""');
      await choose(page, panelEditPage, 'Filter property', 'name');

      await expect(response).toBeOK();
      await row.getByText(/^1( warning)?$/).hover();
      await expect(page.getByRole('tooltip')).toContainText('1 filter condition was ignored because it is incomplete.');
    });

    test('should clear selections with the keyboard', async ({ panelEditPage, page }) => {
      const row = panelEditPage.getQueryEditorRow('A');
      await choose(page, panelEditPage, 'Entity set', 'Temperatures');
      await choose(page, panelEditPage, 'Time property', 'time');

      await row.getByRole('combobox', { name: 'Time property', exact: true }).press('Delete');
      await expect(row.getByText('time', { exact: true })).toHaveCount(0);
      await expect(row.getByText('Temperatures', { exact: true })).toBeVisible();

      await row.getByRole('combobox', { name: 'Entity set', exact: true }).press('Backspace');
      await expect(row.getByText('Temperatures', { exact: true })).toHaveCount(0);
    });

    test('should return one series per value of the series properties', async ({ panelEditPage, page }) => {
      const row = panelEditPage.getQueryEditorRow('A');
      await choose(page, panelEditPage, 'Entity set', 'Temperatures');
      await choose(page, panelEditPage, 'Time property', 'time');
      await row.getByRole('button', { name: '+ Select' }).click();
      await choose(page, panelEditPage, 'Select property', 'temperature');
      const queryPart = '"seriesProperties":[{"name":"room"';
      let queryCount = 0;
      page.on('request', (req) => (queryCount += (req.postData() ?? '').includes(queryPart) ? 1 : 0));
      const response = queryResponseContaining(page, queryPart);
      await choose(page, panelEditPage, 'Series by', 'room');

      await expect(response).toBeOK();
      expect(seriesLabelsOf(await (await response).json(), 'A')).toEqual(roomLabels);
      expect(queryCount).toBe(1);
    });

    test.describe('in a narrow window', () => {
      test.use({ viewport: { width: 1024, height: 900 } });

      test('should show all fields', async ({ panelEditPage, page }) => {
        const row = panelEditPage.getQueryEditorRow('A');
        await choose(page, panelEditPage, 'Entity set', 'Temperatures');
        await choose(page, panelEditPage, 'Time property', 'time');
        await row.getByRole('button', { name: '+ Filter condition' }).click();

        const visibleSelect = (name: string) =>
          row
            .locator('.gf-form-select-box__control')
            .filter({ has: page.getByRole('combobox', { name, exact: true }) });
        const rowBox = (await row.boundingBox())!;
        for (const field of [
          visibleSelect('Time property'),
          visibleSelect('Filter operator'),
          row.getByRole('combobox', { name: 'Series by', exact: true }),
          row.getByRole('textbox', { name: 'Filter value' }),
          row.getByRole('button', { name: '-', exact: true }),
        ]) {
          const box = (await field.boundingBox())!;
          expect(box.x + box.width).toBeLessThanOrEqual(rowBox.x + rowBox.width);
        }
      });
    });

    test('should query entity set within dashboard time range', async ({ panelEditPage, page }) => {
      const row = panelEditPage.getQueryEditorRow('A');
      await choose(page, panelEditPage, 'Entity set', 'Temperatures');
      await choose(page, panelEditPage, 'Time property', 'time');
      await row.getByRole('button', { name: '+ Select' }).click();
      const response = queryResponseContaining(page, '"value1"');
      await choose(page, panelEditPage, 'Select property', 'value1');

      await expect(response).toBeOK();
      await expect(panelEditPage.panel.fieldNames).toContainText(['time', 'value1']);
      await expect(panelEditPage.panel.data.first()).toBeVisible();
    });
  });
}

test('should show why the metadata cannot be loaded', async ({ createDataSource, dashboardPage, page }) => {
  const ds = await createDataSource({
    type: 'dvelop-odata-datasource',
    name: `missing-service-${Date.now()}`,
    url: 'http://test-server:4004/odata/v4/missing',
  });
  await dashboardPage.goto();
  const panelEditPage = await dashboardPage.addPanel();
  await panelEditPage.datasource.set(ds.name);

  await expect(panelEditPage.getQueryEditorRow('A').getByRole('alert')).toContainText(
    'the service returned status code 404, check the URL'
  );
  await expect(page.getByText('the service returned status code 404, check the URL')).toHaveCount(1);
});
