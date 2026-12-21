import { expect, test } from '@grafana/plugin-e2e';
import { Page, Response } from '@playwright/test';
import { valuesOf } from './frames';

test.use({ viewport: { width: 1280, height: 1200 } });

function filterInput(page: Page) {
  return page.getByTestId('data-testid template variable').filter({ hasText: 'Filters' }).getByRole('combobox').last();
}

function responseFor(page: Page, ...requestParts: string[]) {
  return page.waitForResponse((res) => {
    const postData = res.request().postData() ?? '';
    return res.url().includes('/api/ds/query') && requestParts.every((part) => postData.includes(part));
  });
}

async function valuesIn(response: Promise<Response>, fieldName: string) {
  const [frame] = (await (await response).json()).results.A.frames;
  const values = valuesOf(frame, fieldName);
  expect(values.length).toBeGreaterThan(0);
  return [...new Set(values)].sort();
}

test('a filter offers the properties of the panels and applies only where the property exists', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  page,
}) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'smart_home_dashboard.json' });
  const queryParams = new URLSearchParams({ 'var-room': '$__all' });
  const dashboardPage = await gotoDashboardPage({ ...dashboard, queryParams });
  await expect(dashboardPage.getPanelByTitle('Events in All').locator).toBeVisible();

  await filterInput(page).click();
  const keys = page.getByRole('option');
  await expect(keys.getByText('isOutdoor', { exact: true })).toBeVisible();
  await expect(keys.getByText('name', { exact: true })).toHaveCount(0);
  await keys.getByText('level', { exact: true }).click();
  const operators = page.getByRole('option');
  await expect(operators.getByText('=|', { exact: true })).toBeVisible();
  await operators.getByText('=', { exact: true }).click();
  await expect(page.getByRole('option')).toHaveText(['error', 'info', 'warning']);
  const events = responseFor(
    page,
    '"format":"Logs"',
    '"name":"level","type":"Edm.String"},"operator":"eq","value":"error"'
  );
  const temperatures = responseFor(page, '"name":"Temperatures"', '"seriesProperties"');
  await page.getByRole('option').getByText('error', { exact: true }).click();

  await expect(events).toBeOK();
  expect(await valuesIn(events, 'level')).toEqual(['error']);
  await expect(temperatures).toBeOK();
  expect((await temperatures).request().postData()).not.toContain('"level"');
  await expect(dashboardPage).toHavePanelErrors(0);
});

test('a filter matches several values and patterns', async ({ gotoDashboardPage, readProvisionedDashboard, page }) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'smart_home_dashboard.json' });
  const queryParams = new URLSearchParams([
    ['var-room', '$__all'],
    ['var-filters', 'room|=__gfp__|Kitchen|Bathroom'],
    ['var-filters', 'device|!~|sensor$__gfp__contact$'],
  ]);
  const events = responseFor(page, '"format":"Logs"', '"operator":"notMatchesPattern"');

  const dashboardPage = await gotoDashboardPage({ ...dashboard, queryParams });

  await expect(events).toBeOK();
  expect(await valuesIn(events, 'room')).toEqual(['Bathroom', 'Kitchen']);
  expect(await valuesIn(events, 'device')).toEqual(['Light', 'Smoke detector', 'Thermostat']);
  await expect(dashboardPage).toHavePanelErrors(0);
});
