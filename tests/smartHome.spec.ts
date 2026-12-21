import { expect, test } from '@grafana/plugin-e2e';
import { Page, Response } from '@playwright/test';
import { collectQueryResponses, framesOf, valuesOf, waitForPanelResponses } from './frames';

const panelCount = 5;

test.use({ viewport: { width: 1280, height: 1200 } });

async function toggleRooms(page: Page, ...rooms: string[]) {
  const variable = page
    .getByTestId('data-testid template variable')
    .filter({ hasText: 'Room' })
    .getByRole('combobox');
  await variable.focus();
  await page.keyboard.press('ArrowDown');
  for (const room of rooms) {
    await page.getByRole('option', { name: room, exact: true }).click();
  }
  await variable.blur();
}

async function roomsIn(response: Promise<Response>) {
  const [frame] = (await (await response).json()).results.A.frames;
  const rooms = valuesOf(frame, 'room');
  expect(rooms.length).toBeGreaterThan(0);
  return [...new Set(rooms)].sort();
}

function logsResponseFor(page: Page, requestPart: string) {
  return page.waitForResponse((res) => {
    const postData = res.request().postData() ?? '';
    return (
      res.url().includes('/api/ds/query') && postData.includes('"format":"Logs"') && postData.includes(requestPart)
    );
  });
}

test('every panel of the smart home dashboard shows the selected room', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  page,
}) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'smart_home_dashboard.json' });
  const queries = collectQueryResponses(page);

  const dashboardPage = await gotoDashboardPage(dashboard);
  const panelResponses = await waitForPanelResponses(queries, panelCount);
  await dashboardPage.waitForPanelsQueriesToComplete({ scrollAll: true });

  expect(queries.failed).toEqual([]);
  await expect(dashboardPage).toHavePanelErrors(0);
  expect(panelResponses).toHaveLength(panelCount);
  for (const res of panelResponses) {
    expect(res.request().postData()).toContain('"value":"Kitchen"');
  }
  await expect(dashboardPage.getPanelByTitle('Average temperature').locator).toContainText(/\d+\.\d\s?°C/);
  for (const title of ['Events', 'Warnings and errors']) {
    await expect(dashboardPage.getPanelByTitle(title).locator.getByText(/^\d+$/)).toBeVisible();
  }
  await expect(dashboardPage.getPanelByTitle('Temperature in Kitchen').locator).toBeVisible();
  await expect(dashboardPage.getPanelByTitle('Events in Kitchen').locator).toBeVisible();
  const [frame] = await framesOf(queries.succeeded, '"format":"Logs"');
  const rooms = valuesOf(frame, 'room');
  expect(rooms.length).toBeGreaterThan(0);
  expect(new Set(rooms)).toEqual(new Set(['Kitchen']));
});

test('changing the room after opening the panel menu queries the new room', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  page,
}) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'smart_home_dashboard.json' });
  const dashboardPage = await gotoDashboardPage(dashboard);
  const panel = dashboardPage.getPanelByTitle('Events in Kitchen');
  await expect(panel.locator).toBeVisible();

  await panel.clickOnMenuItem('Inspect');
  await page.keyboard.press('Escape');
  const response = logsResponseFor(page, '"value":"Bedroom"');
  await toggleRooms(page, 'Kitchen', 'Bedroom');

  await expect(response).toBeOK();
  expect(await roomsIn(response)).toEqual(['Bedroom']);
  await expect(dashboardPage.getPanelByTitle('Events in Bedroom').locator).toBeVisible();
});

test('room names with apostrophes are escaped in text filters', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  page,
}) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'smart_home_dashboard.json' });
  const dashboardPage = await gotoDashboardPage(dashboard);
  await expect(dashboardPage.getPanelByTitle('Events in Kitchen').locator).toBeVisible();

  const response = logsResponseFor(page, 'Children');
  await toggleRooms(page, 'Kitchen', "Children's room");

  await expect(response).toBeOK();
  expect((await response).request().postData()).toContain("Children''s room");
  expect(await roomsIn(response)).toEqual(["Children's room"]);
  await expect(dashboardPage.getPanelByTitle("Events in Children's room").locator).toBeVisible();
});

test('several rooms can be selected', async ({ gotoDashboardPage, readProvisionedDashboard, page }) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'smart_home_dashboard.json' });
  const dashboardPage = await gotoDashboardPage(dashboard);
  await expect(dashboardPage.getPanelByTitle('Events in Kitchen').locator).toBeVisible();

  const response = logsResponseFor(page, '"values":["Kitchen","Bedroom"]');
  await toggleRooms(page, 'Bedroom');

  await expect(response).toBeOK();
  expect(await roomsIn(response)).toEqual(['Bedroom', 'Kitchen']);
  const temperatures = dashboardPage.getPanelByTitle('Temperature in Kitchen + Bedroom').locator;
  for (const room of ['Bedroom', 'Kitchen']) {
    await expect(temperatures.getByText(room, { exact: true })).toBeVisible();
  }
});

test('All shows every entity, also those without a room', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  page,
}) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'smart_home_dashboard.json' });
  const dashboardPage = await gotoDashboardPage(dashboard);
  await expect(dashboardPage.getPanelByTitle('Events in Kitchen').locator).toBeVisible();

  const response = logsResponseFor(page, '"filterConditions":[]');
  await toggleRooms(page, 'All');

  await expect(response).toBeOK();
  expect(await roomsIn(response)).toHaveLength(6);
  await expect(dashboardPage.getPanelByTitle('Temperature in All').locator.getByText('null')).toBeVisible();
});
