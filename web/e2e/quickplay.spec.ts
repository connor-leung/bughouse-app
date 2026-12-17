import { expect, test } from '@playwright/test';
import { enterName, square } from './helpers';

test('quick play: move, resign, rematch', async ({ page }) => {
  await enterName(page, 'Solo');
  await page.getByRole('button', { name: 'Quick Play vs Bots' }).click();
  await expect(page).toHaveURL(/\/game\/T[A-Z0-9]{8}$/);
  const firstUrl = page.url();

  // Two boards, four clocks, and the Live indicator.
  await expect(page.getByText('Live')).toBeVisible();
  await expect(page.locator('[data-square="e2"]')).toHaveCount(2);
  await expect(page.getByText(/^\d+:\d\d$/).first()).toBeVisible();

  // The human is board 1 white and moves first: e2 → e4.
  await square(page, 'e2').click();
  await square(page, 'e4').click();
  await expect(square(page, 'e4').locator('[data-piece], svg').first()).toBeVisible();
  await expect(square(page, 'e2').locator('svg')).toHaveCount(0);

  // Resign (confirm dialog) → Defeat banner.
  page.once('dialog', (d) => d.accept());
  await page.getByRole('button', { name: 'Resign' }).click();
  await expect(page.getByText('Defeat')).toBeVisible();

  // Bots don't vote, so a lone human's vote is enough for a rematch.
  await page.getByRole('button', { name: 'Rematch' }).click();
  await expect(page).not.toHaveURL(firstUrl);
  await expect(page).toHaveURL(/\/game\/[A-Z0-9]{8}$/);
  await expect(page.getByText('Live')).toBeVisible();
});
