import { expect, test } from '@grafana/plugin-e2e';
import { Page } from '@playwright/test';

async function choose(page: Page, select: string, option: string) {
  await page.getByRole('combobox', { name: select, exact: true }).focus();
  await page.keyboard.press('ArrowDown');
  await page.getByRole('option', { name: option, exact: true }).click();
}

test('annotation query should return events', async ({ annotationEditPage, readProvisionedDataSource, page }) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml', name: 'OData-Test' });
  await annotationEditPage.datasource.set(ds.name);
  await choose(page, 'Entity set', 'Temperatures');
  await choose(page, 'Time property', 'time');
  await page.getByRole('button', { name: '+ Select' }).click();
  await choose(page, 'Select property', 'id');

  await expect(annotationEditPage.runQuery()).toBeOK();
  await expect(page.getByText(/\d+ events \(from 2 fields\)/)).toBeVisible();
});
