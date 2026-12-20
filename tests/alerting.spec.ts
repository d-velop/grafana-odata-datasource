import { expect, test } from '@grafana/plugin-e2e';
import { roomLabels, seriesLabelsOf } from './frames';

type Panel = { title: string; targets: object[] };

const expressions = { type: '__expr__', uid: '__expr__' };

for (const title of ['Temperature by room', 'Temperature by room (V2)']) {
  test(`alert expression should return one result per series of the panel ${title}`, async ({
    readProvisionedDashboard,
    request,
  }) => {
    const dashboard = await readProvisionedDashboard({ fileName: 'test_dashboard.json' });
    const { panels } = dashboard as unknown as { panels: Panel[] };
    const query = panels.find((panel) => panel.title === title)!.targets[0];

    const response = await request.post('/api/ds/query', {
      data: {
        from: 'now-24h',
        to: 'now',
        queries: [
          query,
          { refId: 'B', datasource: expressions, type: 'reduce', reducer: 'mean', expression: 'A' },
          {
            refId: 'C',
            datasource: expressions,
            type: 'threshold',
            expression: 'B',
            conditions: [{ evaluator: { type: 'gt', params: [15] } }],
          },
        ],
      },
    });

    await expect(response).toBeOK();
    const result = await response.json();
    expect(seriesLabelsOf(result, 'C')).toEqual(roomLabels);
    expect(result.results.C.frames.map((frame: { data: { values: number[][] } }) => frame.data.values[0][0])).toEqual([
      1, 1, 1, 1, 1, 1, 0,
    ]);
  });
}

test('alert expression should use the latest value', async ({ readProvisionedDashboard, request }) => {
  const dashboard = await readProvisionedDashboard({ fileName: 'test_dashboard.json' });
  const { panels } = dashboard as unknown as { panels: Panel[] };
  const query = panels.find((panel) => panel.title === 'Outdoor temperature')!.targets[0];

  const response = await request.post('/api/ds/query', {
    data: {
      from: 'now-24h',
      to: 'now',
      queries: [query, { refId: 'B', datasource: expressions, type: 'reduce', reducer: 'last', expression: 'A' }],
    },
  });

  await expect(response).toBeOK();
  const { A, B } = (await response.json()).results;
  const [times, temperatures]: number[][] = A.frames[0].data.values;
  expect(B.frames[0].data.values[0][0]).toBe(temperatures[times.indexOf(Math.max(...times))]);
});
