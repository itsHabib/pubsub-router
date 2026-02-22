import { describe, it, expect } from 'vitest'
import {
  subscriptionNameSchema,
  filterSchema,
  createSubscriptionSchema,
  updateSubscriptionSchema,
} from '../subscription'

const validBase = {
  name: 'my-subscription',
  topic_id: 'topic-abc',
  target_endpoint: 'grpc://localhost:9090',
  target_method: 'my.Service/Method',
}

describe('subscriptionNameSchema', () => {
  it('accepts a valid lowercase subscription name', () => {
    expect(subscriptionNameSchema.safeParse('my-sub').success).toBe(true)
  })

  it('rejects a name starting with a digit', () => {
    expect(subscriptionNameSchema.safeParse('1-sub').success).toBe(false)
  })

  it('rejects a name with uppercase letters', () => {
    expect(subscriptionNameSchema.safeParse('MySub').success).toBe(false)
  })

  it('rejects a name shorter than 3 characters', () => {
    expect(subscriptionNameSchema.safeParse('ab').success).toBe(false)
  })

  it('accepts a name of exactly 3 characters', () => {
    expect(subscriptionNameSchema.safeParse('abc').success).toBe(true)
  })

  it('rejects a name longer than 128 characters', () => {
    const name = 'a' + 'b'.repeat(128)
    expect(subscriptionNameSchema.safeParse(name).success).toBe(false)
  })
})

describe('filterSchema', () => {
  it('accepts an empty filter object', () => {
    expect(filterSchema.safeParse({}).success).toBe(true)
  })

  it('accepts a valid filter with string keys and values', () => {
    expect(filterSchema.safeParse({ env: 'production', region: 'us-east-1' }).success).toBe(true)
  })

  it('rejects a filter with more than 10 entries', () => {
    const filter: Record<string, string> = {}
    for (let i = 0; i < 11; i++) {
      filter[`key${i}`] = `value${i}`
    }
    expect(filterSchema.safeParse(filter).success).toBe(false)
  })

  it('rejects a filter with exactly 10 entries (valid)', () => {
    const filter: Record<string, string> = {}
    for (let i = 0; i < 10; i++) {
      filter[`key${i}`] = `value${i}`
    }
    expect(filterSchema.safeParse(filter).success).toBe(true)
  })

  it('rejects a value that exceeds 64 characters', () => {
    const longValue = 'x'.repeat(65)
    expect(filterSchema.safeParse({ env: longValue }).success).toBe(false)
  })

  it('rejects an empty-string value', () => {
    expect(filterSchema.safeParse({ env: '' }).success).toBe(false)
  })
})

describe('createSubscriptionSchema', () => {
  it('accepts a minimal valid input', () => {
    const result = createSubscriptionSchema.safeParse(validBase)
    expect(result.success).toBe(true)
  })

  it('accepts a fully specified valid input', () => {
    const result = createSubscriptionSchema.safeParse({
      ...validBase,
      filter: { env: 'prod' },
      retry_max_attempts: 5,
      retry_initial_backoff_ms: 200,
      retry_max_backoff_ms: 1000,
      retry_backoff_multiplier: 2.0,
      dlq_enabled: true,
      enabled: false,
    })
    expect(result.success).toBe(true)
  })

  it('rejects target_endpoint not starting with grpc:// or grpcs://', () => {
    const result = createSubscriptionSchema.safeParse({
      ...validBase,
      target_endpoint: 'http://localhost:9090',
    })
    expect(result.success).toBe(false)
  })

  it('accepts target_endpoint starting with grpcs://', () => {
    const result = createSubscriptionSchema.safeParse({
      ...validBase,
      target_endpoint: 'grpcs://secure-host:9090',
    })
    expect(result.success).toBe(true)
  })

  it('rejects retry_max_attempts = 0', () => {
    const result = createSubscriptionSchema.safeParse({ ...validBase, retry_max_attempts: 0 })
    expect(result.success).toBe(false)
  })

  it('rejects retry_max_attempts > 20', () => {
    const result = createSubscriptionSchema.safeParse({ ...validBase, retry_max_attempts: 21 })
    expect(result.success).toBe(false)
  })

  it('accepts retry_max_attempts = 20 (boundary)', () => {
    const result = createSubscriptionSchema.safeParse({ ...validBase, retry_max_attempts: 20 })
    expect(result.success).toBe(true)
  })

  it('rejects retry_initial_backoff_ms < 100', () => {
    const result = createSubscriptionSchema.safeParse({
      ...validBase,
      retry_initial_backoff_ms: 99,
    })
    expect(result.success).toBe(false)
  })

  it('rejects retry_initial_backoff_ms > 60000', () => {
    const result = createSubscriptionSchema.safeParse({
      ...validBase,
      retry_initial_backoff_ms: 60001,
    })
    expect(result.success).toBe(false)
  })

  it('rejects retry_max_backoff_ms > 300000', () => {
    const result = createSubscriptionSchema.safeParse({
      ...validBase,
      retry_max_backoff_ms: 300001,
    })
    expect(result.success).toBe(false)
  })

  it('rejects retry_backoff_multiplier < 1.0', () => {
    const result = createSubscriptionSchema.safeParse({
      ...validBase,
      retry_backoff_multiplier: 0.9,
    })
    expect(result.success).toBe(false)
  })

  it('rejects retry_backoff_multiplier > 10.0', () => {
    const result = createSubscriptionSchema.safeParse({
      ...validBase,
      retry_backoff_multiplier: 10.1,
    })
    expect(result.success).toBe(false)
  })

  describe('cross-field: retry_max_backoff_ms >= retry_initial_backoff_ms', () => {
    it('rejects when retry_max_backoff_ms < retry_initial_backoff_ms', () => {
      const result = createSubscriptionSchema.safeParse({
        ...validBase,
        retry_initial_backoff_ms: 5000,
        retry_max_backoff_ms: 1000,
      })
      expect(result.success).toBe(false)
      if (!result.success) {
        const paths = result.error.issues.map((i) => i.path.join('.'))
        expect(paths).toContain('retry_max_backoff_ms')
      }
    })

    it('accepts when retry_max_backoff_ms equals retry_initial_backoff_ms', () => {
      const result = createSubscriptionSchema.safeParse({
        ...validBase,
        retry_initial_backoff_ms: 1000,
        retry_max_backoff_ms: 1000,
      })
      expect(result.success).toBe(true)
    })

    it('accepts when retry_max_backoff_ms > retry_initial_backoff_ms', () => {
      const result = createSubscriptionSchema.safeParse({
        ...validBase,
        retry_initial_backoff_ms: 500,
        retry_max_backoff_ms: 10000,
      })
      expect(result.success).toBe(true)
    })

    it('skips cross-field check when only one of the two fields is provided', () => {
      const resultOnlyInitial = createSubscriptionSchema.safeParse({
        ...validBase,
        retry_initial_backoff_ms: 5000,
      })
      expect(resultOnlyInitial.success).toBe(true)

      const resultOnlyMax = createSubscriptionSchema.safeParse({
        ...validBase,
        retry_max_backoff_ms: 500,
      })
      expect(resultOnlyMax.success).toBe(true)
    })
  })

  it('rejects a missing required name field', () => {
    const { name: _omitted, ...withoutName } = validBase
    const result = createSubscriptionSchema.safeParse(withoutName)
    expect(result.success).toBe(false)
  })

  it('rejects an invalid filter', () => {
    const result = createSubscriptionSchema.safeParse({
      ...validBase,
      filter: { env: '' },
    })
    expect(result.success).toBe(false)
  })
})

describe('updateSubscriptionSchema', () => {
  it('accepts an empty object (all fields optional)', () => {
    const result = updateSubscriptionSchema.safeParse({})
    expect(result.success).toBe(true)
  })

  it('accepts a partial update with only enabled field', () => {
    const result = updateSubscriptionSchema.safeParse({ enabled: false })
    expect(result.success).toBe(true)
  })

  it('accepts updating target_endpoint with grpcs://', () => {
    const result = updateSubscriptionSchema.safeParse({
      target_endpoint: 'grpcs://secure-host:443',
    })
    expect(result.success).toBe(true)
  })

  it('rejects target_endpoint not starting with grpc:// or grpcs://', () => {
    const result = updateSubscriptionSchema.safeParse({
      target_endpoint: 'https://my-service.com',
    })
    expect(result.success).toBe(false)
  })

  it('rejects retry_max_attempts out of range in update', () => {
    const result = updateSubscriptionSchema.safeParse({ retry_max_attempts: 25 })
    expect(result.success).toBe(false)
  })

  describe('cross-field validation in update', () => {
    it('rejects when retry_max_backoff_ms < retry_initial_backoff_ms', () => {
      const result = updateSubscriptionSchema.safeParse({
        retry_initial_backoff_ms: 5000,
        retry_max_backoff_ms: 1000,
      })
      expect(result.success).toBe(false)
    })

    it('accepts when retry_max_backoff_ms >= retry_initial_backoff_ms', () => {
      const result = updateSubscriptionSchema.safeParse({
        retry_initial_backoff_ms: 1000,
        retry_max_backoff_ms: 5000,
      })
      expect(result.success).toBe(true)
    })
  })
})
