import { expect, test } from '@grafana/plugin-e2e';

test('provisioned test dashboard should render all panels without errors', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 2400 });
  const dashboard = await readProvisionedDashboard({ fileName: 'test_dashboard.json' });
  const failedQueries: string[] = [];
  page.on('response', (res) => {
    if (res.url().includes('/api/ds/query') && !res.ok()) {
      failedQueries.push(`${res.status()} ${res.request().postData()}`);
    }
  });
  const dashboardPage = await gotoDashboardPage(dashboard);
  await dashboardPage.waitForPanelsQueriesToComplete({ scrollAll: true });

  expect(failedQueries).toEqual([]);
  await expect(dashboardPage).toHavePanelErrors(0);
  for (const title of ['Temperatures table', 'Temperatures table (mocked)']) {
    await expect(dashboardPage.getPanelByTitle(title).data.first()).toBeVisible();
  }
  for (const title of ['Room filter', 'Room filter (V2)']) {
    const panel = dashboardPage.getPanelByTitle(title);
    await panel.scrollIntoView();
    await expect(panel.data).toHaveText(['Room 1']);
  }
  for (const title of ['Temperatures count', 'Temperatures count (V2)']) {
    const panel = dashboardPage.getPanelByTitle(title);
    await panel.scrollIntoView();
    await expect(panel.locator.getByText(/^\d+$/)).toBeVisible();
  }
  for (const title of ['Temperatures logs', 'Temperatures logs (V2)']) {
    const panel = dashboardPage.getPanelByTitle(title);
    await panel.scrollIntoView();
    await expect(panel.locator).toContainText(/\d{2}:\d{2}:\d{2}\.\d{3}\s*[CFK]/);
  }
});

test('annotation query of the provisioned test dashboard should return events', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  page,
}) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'test_dashboard.json' });
  const response = page.waitForResponse(
    (res) => res.url().includes('/api/ds/query') && (res.request().postData() ?? '').includes('"refId":"Anno"')
  );

  await gotoDashboardPage(dashboard);

  await expect(response).toBeOK();
  const [frame] = (await (await response).json()).results.Anno.frames;
  expect(frame.schema.fields[0].type).toBe('time');
  expect(frame.data.values[0].length).toBeGreaterThan(0);
});
