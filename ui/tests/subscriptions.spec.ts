import { test, expect } from '@playwright/test'

test.describe('Subscriptions', () => {
  test('shows subscriptions list page', async ({ page }) => {
    await page.goto('/#/subscriptions')
    await expect(page.getByRole('heading', { name: 'Subscriptions' })).toBeVisible()
    await expect(
      page.getByText(/No subscriptions yet/).or(page.getByRole('table'))
    ).toBeVisible()
  })

  test('navigates to create subscription form', async ({ page }) => {
    await page.goto('/#/subscriptions')
    await page.getByRole('link', { name: /New Subscription/i }).click()
    await expect(page).toHaveURL(/#\/subscriptions\/new/)
    await expect(page.getByRole('heading', { name: 'Create Subscription' })).toBeVisible()
  })
})
