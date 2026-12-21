import { DataFrameJSON } from '@grafana/data';
import { expect, Page, Response } from '@playwright/test';

export function valuesOf(frame: DataFrameJSON, fieldName: string): unknown[] {
  const index = frame.schema!.fields.findIndex((field) => field.name === fieldName);
  return frame.data!.values[index];
}

export const roomLabels = ['Bathroom', 'Bedroom', "Children's room", 'Hallway', 'Kitchen', 'Living room', 'null'].map(
  (room) => ({ room })
);

type QueryResult = { results: Record<string, { frames: DataFrameJSON[] }> };

export function seriesLabelsOf({ results }: QueryResult, refId: string) {
  return results[refId].frames.map((frame) => frame.schema!.fields.find((field) => field.type === 'number')!.labels);
}

type QueryResponses = { failed: string[]; succeeded: Response[] };

export function collectQueryResponses(page: Page): QueryResponses {
  const failed: string[] = [];
  const succeeded: Response[] = [];
  page.on('response', (res) => {
    if (!res.url().includes('/api/ds/query')) {
      return;
    }
    if (res.ok()) {
      succeeded.push(res);
    } else {
      failed.push(`${res.status()} ${res.request().postData()}`);
    }
  });
  return { failed, succeeded };
}

export async function waitForPanelResponses(queries: QueryResponses, panelCount: number): Promise<Response[]> {
  const panelResponses = () =>
    queries.succeeded.filter((res) => !/"refId":"(Anno|Variable)"/.test(res.request().postData() ?? ''));
  await expect
    .poll(() => queries.failed.length + panelResponses().length, { timeout: 20_000 })
    .toBeGreaterThanOrEqual(panelCount);
  return panelResponses();
}

export async function framesOf(responses: Response[], ...requestParts: string[]): Promise<DataFrameJSON[]> {
  const matching = responses.filter((res) =>
    requestParts.every((part) => (res.request().postData() ?? '').includes(part))
  );
  return Promise.all(matching.map(async (res) => (await res.json()).results.A.frames[0]));
}
