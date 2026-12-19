import { DataFrameJSON } from '@grafana/data';
import { expect, test } from '@grafana/plugin-e2e';
import { Response } from '@playwright/test';
import { valuesOf } from './frames';

const knownDeviceEventMessage =
  /Window opened|Window closed|Motion detected|Light switched o(n|ff)|Heating set to|Self-test passed|Window open for 30 minutes|Battery low|Thermostat offline|Smoke detector not responding/;

async function framesOf(responses: Response[], requestPart: string): Promise<DataFrameJSON[]> {
  const matching = responses.filter((res) => (res.request().postData() ?? '').includes(requestPart));
  return Promise.all(matching.map(async (res) => (await res.json()).results.A.frames[0]));
}

test('provisioned test dashboard should render all panels without errors', async ({
  gotoDashboardPage,
  readProvisionedDashboard,
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 2400 });
  const dashboard = await readProvisionedDashboard({ fileName: 'test_dashboard.json' });
  const failedQueries: string[] = [];
  const deviceEventResponses: Response[] = [];
  page.on('response', (res) => {
    if (!res.url().includes('/api/ds/query')) {
      return;
    }
    if (!res.ok()) {
      failedQueries.push(`${res.status()} ${res.request().postData()}`);
    } else if ((res.request().postData() ?? '').includes('"DeviceEvents"')) {
      deviceEventResponses.push(res);
    }
  });
  const dashboardPage = await gotoDashboardPage(dashboard);
  await dashboardPage.waitForPanelsQueriesToComplete({ scrollAll: true });

  expect(failedQueries).toEqual([]);
  await expect(dashboardPage).toHavePanelErrors(0);
  for (const title of ['Temperatures table', 'Temperatures table (mocked)']) {
    await expect(dashboardPage.getPanelByTitle(title).data.first()).toBeVisible();
  }
  for (const room of ['Kitchen', "Children's room"]) {
    for (const title of [`${room} events`, `${room} events (V2)`]) {
      const panel = dashboardPage.getPanelByTitle(title);
      await panel.scrollIntoView();
      await expect(panel.data.filter({ hasText: room }).first()).toBeVisible();
    }
    const frames = await framesOf(deviceEventResponses, `"value":"${room}"`);
    expect(frames).toHaveLength(2);
    for (const frame of frames) {
      const rooms = valuesOf(frame, 'room');
      expect(rooms.length).toBeGreaterThan(0);
      expect(new Set(rooms)).toEqual(new Set([room]));
    }
  }
  for (const title of ['Temperatures count', 'Temperatures count (V2)']) {
    const panel = dashboardPage.getPanelByTitle(title);
    await panel.scrollIntoView();
    await expect(panel.locator.getByText(/^\d+$/)).toBeVisible();
  }
  for (const title of ['Device events', 'Device events (V2)']) {
    const panel = dashboardPage.getPanelByTitle(title);
    await panel.scrollIntoView();
    await expect(panel.locator).toContainText(knownDeviceEventMessage);
  }
  const logFrames = await framesOf(deviceEventResponses, '"format":"Logs"');
  expect(logFrames).toHaveLength(2);
  for (const frame of logFrames) {
    expect([...new Set(valuesOf(frame, 'level'))].sort()).toEqual(['error', 'info', 'warning']);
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
