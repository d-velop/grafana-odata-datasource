import { DashboardPage, expect, test } from '@grafana/plugin-e2e';
import { Page } from '@playwright/test';
import { collectQueryResponses, framesOf, valuesOf, waitForPanelResponses } from './frames';

const panelCount = 5;

test.use({ viewport: { width: 1280, height: 1200 } });

async function selectRoom(dashboardPage: DashboardPage, page: Page, from: string, to: string) {
  await dashboardPage
    .getByGrafanaSelector(
      dashboardPage.ctx.selectors.pages.Dashboard.SubMenu.submenuItemValueDropDownValueLinkTexts(from)
    )
    .click();
  await page.getByRole('option', { name: to, exact: true }).click();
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
  await selectRoom(dashboardPage, page, 'Kitchen', 'Bedroom');

  await expect(response).toBeOK();
  const [frame] = (await (await response).json()).results.A.frames;
  const rooms = valuesOf(frame, 'room');
  expect(rooms.length).toBeGreaterThan(0);
  expect(new Set(rooms)).toEqual(new Set(['Bedroom']));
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
  await selectRoom(dashboardPage, page, 'Kitchen', "Children's room");

  await expect(response).toBeOK();
  expect((await response).request().postData()).toContain("Children''s room");
  const [frame] = (await (await response).json()).results.A.frames;
  const rooms = valuesOf(frame, 'room');
  expect(rooms.length).toBeGreaterThan(0);
  expect(new Set(rooms)).toEqual(new Set(["Children's room"]));
  await expect(dashboardPage.getPanelByTitle("Events in Children's room").locator).toBeVisible();
});
