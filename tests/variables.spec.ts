import { expect, test } from '@grafana/plugin-e2e';
import { valuesOf } from './frames';

const panelTitle = 'Events in the selected room';

test('changing a variable after opening the panel menu queries the new value', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  selectors,
  page,
}) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'variables_dashboard.json' });
  const dashboardPage = await gotoDashboardPage(dashboard);
  const panel = dashboardPage.getPanelByTitle(panelTitle);
  await expect(panel.data.filter({ hasText: 'Kitchen' }).first()).toBeVisible();

  await panel.clickOnMenuItem('Inspect');
  await page.keyboard.press('Escape');
  await dashboardPage
    .getByGrafanaSelector(selectors.pages.Dashboard.SubMenu.submenuItemValueDropDownValueLinkTexts('Kitchen'))
    .click();
  await page.getByRole('option', { name: 'Bedroom', exact: true }).click();

  await expect(panel.data.filter({ hasText: 'Bedroom' }).first()).toBeVisible();
  await expect(panel.data.filter({ hasText: 'Kitchen' })).toHaveCount(0);
});

test('variable values with apostrophes are escaped in text filters', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  selectors,
  page,
}) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'variables_dashboard.json' });
  const dashboardPage = await gotoDashboardPage(dashboard);
  const panel = dashboardPage.getPanelByTitle(panelTitle);
  await expect(panel.data.filter({ hasText: 'Kitchen' }).first()).toBeVisible();

  const response = page.waitForResponse(
    (res) => res.url().includes('/api/ds/query') && (res.request().postData() ?? '').includes('Children')
  );
  await dashboardPage
    .getByGrafanaSelector(selectors.pages.Dashboard.SubMenu.submenuItemValueDropDownValueLinkTexts('Kitchen'))
    .click();
  await page.getByRole('option', { name: "Children's room", exact: true }).click();

  await expect(response).toBeOK();
  expect((await response).request().postData()).toContain("Children''s room");
  const [frame] = (await (await response).json()).results.A.frames;
  const rooms = valuesOf(frame, 'room');
  expect(rooms.length).toBeGreaterThan(0);
  expect(new Set(rooms)).toEqual(new Set(["Children's room"]));
  await expect(panel.data.filter({ hasText: "Children's room" }).first()).toBeVisible();
});
