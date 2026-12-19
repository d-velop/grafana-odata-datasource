import { DataFrameJSON } from '@grafana/data';
import { Page, Response } from '@playwright/test';

export function valuesOf(frame: DataFrameJSON, fieldName: string): unknown[] {
  const index = frame.schema!.fields.findIndex((field) => field.name === fieldName);
  return frame.data!.values[index];
}

export function collectQueryResponses(page: Page): { failed: string[]; succeeded: Response[] } {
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

export async function framesOf(responses: Response[], ...requestParts: string[]): Promise<DataFrameJSON[]> {
  const matching = responses.filter((res) =>
    requestParts.every((part) => (res.request().postData() ?? '').includes(part))
  );
  return Promise.all(matching.map(async (res) => (await res.json()).results.A.frames[0]));
}
