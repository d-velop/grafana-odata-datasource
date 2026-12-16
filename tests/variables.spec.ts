import { expect, test } from '@grafana/plugin-e2e';

test('changing a variable after opening the panel menu queries the new value', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  selectors,
  page,
}) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'variables_dashboard.json' });
  const dashboardPage = await gotoDashboardPage(dashboard);
  const panel = dashboardPage.getPanelByTitle('Selected room');
  await expect(panel.data).toContainText(['Room 1']);

  await panel.clickOnMenuItem('Inspect');
  await page.keyboard.press('Escape');
  await dashboardPage
    .getByGrafanaSelector(selectors.pages.Dashboard.SubMenu.submenuItemValueDropDownValueLinkTexts('Room 1'))
    .click();
  await page.getByRole('option', { name: 'Room 2', exact: true }).click();

  await expect(panel.data).toContainText(['Room 2']);
});
