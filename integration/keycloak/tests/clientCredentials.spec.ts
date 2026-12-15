import { expect, test } from '@grafana/plugin-e2e';
import { Page } from '@playwright/test';

async function configureClientCredentials(page: Page, clientSecret: string) {
  await page.getByPlaceholder('http://localhost:5000/odata').fill('http://test-server:4004/mock');
  await page.getByRole('switch', { name: /Client credentials/i }).check({ force: true });
  await page
    .getByRole('textbox', { name: 'Token URL' })
    .fill('http://dockerhost:8080/realms/grafana/protocol/openid-connect/token');
  await page.getByRole('textbox', { name: 'Client ID' }).fill('odata-client-credentials');
  await page.locator('#oauth2-client-secret').fill(clientSecret);
}

test('health check should succeed with a token of OAuth2 client credentials', async ({
  createDataSourceConfigPage,
  page,
}) => {
  const configPage = await createDataSourceConfigPage({ type: 'dvelop-odata-datasource' });
  await configureClientCredentials(page, '1fakeClientCredentialsSecret0000');
  await expect(configPage.saveAndTest()).toBeOK();
});

test('health check should fail with a wrong secret of OAuth2 client credentials', async ({
  createDataSourceConfigPage,
  page,
}) => {
  const configPage = await createDataSourceConfigPage({ type: 'dvelop-odata-datasource' });
  await configureClientCredentials(page, 'wrong-secret');
  await expect(configPage.saveAndTest()).not.toBeOK();
  await expect(configPage).toHaveAlert('error', { hasText: 'Invalid client' });
});
