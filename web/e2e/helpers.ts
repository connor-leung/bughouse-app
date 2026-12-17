import { expect, type Page } from '@playwright/test';

/** Goes through name entry so the player lands on /home. */
export async function enterName(page: Page, name: string) {
  await page.goto('/name-entry');
  await page.getByPlaceholder('Display name').fill(name);
  await page.getByRole('button', { name: 'Start Playing' }).click();
  await expect(page).toHaveURL(/\/home$/);
  await expect(page.getByText(`Playing as`)).toContainText(name);
}

/** Centre of a board square, e.g. "e2", within the given board container. */
export function square(page: Page, sq: string) {
  return page.locator(`[data-square="${sq}"]`).first();
}
