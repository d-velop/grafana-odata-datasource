import { expect, test } from '@grafana/plugin-e2e';
import { Page } from '@playwright/test';

async function choose(page: Page, select: string, option: string) {
  await page.getByRole('combobox', { name: select, exact: true }).focus();
  await page.keyboard.press('ArrowDown');
  await page.getByRole('option', { name: option, exact: true }).click();
}

const rooms = ['Bathroom', 'Bedroom', "Children's room", 'Hallway', 'Kitchen', 'Living room'];

for (const name of ['OData-Test', 'OData-Test-V2']) {
  test(`variable should get its values from ${name}`, async ({
    variableEditPage,
    readProvisionedDataSource,
    selectors,
    page,
  }) => {
    const ds = await readProvisionedDataSource({ fileName: 'datasources.yml', name });
    await variableEditPage.setVariableType('Query');
    await variableEditPage.datasource.set(ds.name);
    await choose(page, 'Entity set', 'Rooms');
    await choose(page, 'Value', 'id');
    await choose(page, 'Text', 'name');
    await variableEditPage.runQuery();

    const previews = variableEditPage.getByGrafanaSelector(
      selectors.pages.Dashboard.Settings.Variables.Edit.General.previewOfValuesOption
    );
    await expect(previews).toHaveCount(rooms.length);
    expect((await previews.allInnerTexts()).sort()).toEqual(rooms);
  });
}
