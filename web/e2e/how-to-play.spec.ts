import { expect, test } from '@playwright/test';
import { enterName } from './helpers';

test('how-to-play renders and back navigation works', async ({ page }) => {
  await enterName(page, 'Reader');
  await page.getByRole('button', { name: /how to play/i }).click();
  await expect(page).toHaveURL(/\/how-to-play$/);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();

  await page.goBack();
  await expect(page).toHaveURL(/\/home$/);
});
