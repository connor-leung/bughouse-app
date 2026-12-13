import { expect, test, type Browser, type Page } from '@playwright/test';
import { enterName } from './helpers';

async function player(browser: Browser, name: string): Promise<Page> {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await enterName(page, name);
  return page;
}

test('four players: create, join, ready, play, team chat', async ({ browser }) => {
  test.setTimeout(120_000);
  const [host, b, c, d] = await Promise.all(['Host', 'Bea', 'Cal', 'Dee'].map((n) => player(browser, n)));

  // Host creates a lobby with fixed teams.
  await host.getByRole('button', { name: /lobbies/i }).click();
  await expect(host.getByText('Live')).toBeVisible();
  await host.getByRole('button', { name: '+ Create' }).click();
  await host.getByPlaceholder('Lobby name (optional)').fill('E2E Lobby');
  await host.getByRole('button', { name: 'Random teams' }).click(); // on by default
  await host.getByRole('button', { name: 'Create', exact: true }).click();
  await expect(host).toHaveURL(/\/lobbies\/[A-Z0-9]{6}$/);

  // The others join from the list, taking slots 1, 2, 3 in order.
  for (const p of [b, c, d]) {
    await p.goto('/lobbies');
    const card = p.locator('div', { hasText: 'E2E Lobby' }).filter({ has: p.getByRole('button', { name: 'Join' }) }).last();
    await card.getByRole('button', { name: 'Join' }).click();
    await expect(p).toHaveURL(/\/lobbies\/[A-Z0-9]{6}$/);
    await expect(p.getByText('(you)')).toBeVisible();
  }

  // Everyone readies; the countdown starts and all land in the game.
  for (const p of [host, b, c, d]) {
    await p.getByRole('button', { name: 'Ready', exact: true }).click();
  }
  await expect(host.getByText(/starting/i)).toBeVisible();
  for (const p of [host, b, c, d]) {
    await expect(p).toHaveURL(/\/game\/[A-Z0-9]{6}$/, { timeout: 15_000 });
    await expect(p.getByText('Live')).toBeVisible();
  }

  // Orientation: white sees rank 1 at the bottom, black sees it at the top.
  const rank1Below8 = async (p: Page) => {
    const a1 = await p.locator('[data-square="a1"]').first().boundingBox();
    const a8 = await p.locator('[data-square="a8"]').first().boundingBox();
    return a1!.y > a8!.y;
  };
  expect(await rank1Below8(host)).toBe(true); // board 1 white
  expect(await rank1Below8(b)).toBe(false); // board 1 black
  expect(await rank1Below8(c)).toBe(true); // board 2 white
  expect(await rank1Below8(d)).toBe(false); // board 2 black

  // Team chat: host (b1 white) and Dee (b2 black) are partners.
  for (const p of [host, b, c, d]) await p.getByRole('button', { name: 'Chat' }).click();
  await host.getByPlaceholder('Message...').fill('partner only');
  await host.getByPlaceholder('Message...').press('Enter');
  await expect(d.getByText('partner only')).toBeVisible();
  await expect(b.getByText('partner only')).toHaveCount(0);
  await expect(c.getByText('partner only')).toHaveCount(0);
});
