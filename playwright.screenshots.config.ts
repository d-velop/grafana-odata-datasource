import type { PluginOptions } from '@grafana/plugin-e2e';
import { defineConfig } from '@playwright/test';
import baseConfig from './.config/playwright.config';

export default defineConfig<PluginOptions>(baseConfig, {
  testDir: './integration/screenshots',
  retries: 0,
  workers: 1,
  timeout: 90_000,
  reporter: 'list',
});
