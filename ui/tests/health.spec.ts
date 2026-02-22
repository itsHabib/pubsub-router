import { test, expect } from '@playwright/test'

test.describe('Health View', () => {
  test('shows the health page with a status indicator', async ({ page }) => {
    await page.goto('/#/health')
    await expect(page.getByRole('heading', { name: 'System Health' })).toBeVisible()
    // Health status card should be visible
    await expect(page.getByText(/OK|Degraded|Service Degraded/)).toBeVisible()
  })

  test('shows Grafana and Prometheus links', async ({ page }) => {
    await page.goto('/#/health')
    await expect(page.getByRole('link', { name: /Grafana/i })).toBeVisible()
    await expect(page.getByRole('link', { name: /Prometheus/i })).toBeVisible()
  })
})
