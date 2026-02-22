import { describe, it, expect } from 'vitest'
import { createTopicSchema, topicNameSchema } from '../topic'

describe('topicNameSchema', () => {
  it('accepts a valid lowercase name', () => {
    expect(topicNameSchema.safeParse('my-topic').success).toBe(true)
  })

  it('accepts a name with digits', () => {
    expect(topicNameSchema.safeParse('abc123').success).toBe(true)
  })

  it('rejects a name that starts with a digit', () => {
    expect(topicNameSchema.safeParse('1-topic').success).toBe(false)
  })

  it('rejects a name that starts with an uppercase letter', () => {
    expect(topicNameSchema.safeParse('My-topic').success).toBe(false)
  })

  it('rejects a name that is too short (< 3 characters)', () => {
    // Pattern requires [a-z] then [a-z0-9-]{2,127}, so minimum length is 3
    expect(topicNameSchema.safeParse('ab').success).toBe(false)
  })

  it('rejects a name that is exactly 2 characters', () => {
    expect(topicNameSchema.safeParse('ab').success).toBe(false)
  })

  it('accepts a name that is exactly 3 characters', () => {
    expect(topicNameSchema.safeParse('abc').success).toBe(true)
  })

  it('rejects a name with underscores', () => {
    expect(topicNameSchema.safeParse('my_topic').success).toBe(false)
  })

  it('rejects a name with uppercase letters', () => {
    expect(topicNameSchema.safeParse('myTopic').success).toBe(false)
  })

  it('rejects an empty string', () => {
    expect(topicNameSchema.safeParse('').success).toBe(false)
  })

  it('accepts a 128-character name (max length)', () => {
    // 1 leading letter + 127 chars = 128 total
    const name = 'a' + 'b'.repeat(127)
    expect(topicNameSchema.safeParse(name).success).toBe(true)
  })

  it('rejects a 129-character name (over max length)', () => {
    const name = 'a' + 'b'.repeat(128)
    expect(topicNameSchema.safeParse(name).success).toBe(false)
  })
})

describe('createTopicSchema', () => {
  it('accepts a minimal valid input (name only)', () => {
    const result = createTopicSchema.safeParse({ name: 'my-topic' })
    expect(result.success).toBe(true)
  })

  it('accepts a fully specified valid input', () => {
    const result = createTopicSchema.safeParse({
      name: 'my-topic',
      partitions: 4,
      retention_hours: 48,
    })
    expect(result.success).toBe(true)
    if (result.success) {
      expect(result.data.partitions).toBe(4)
      expect(result.data.retention_hours).toBe(48)
    }
  })

  it('rejects partitions = 0', () => {
    const result = createTopicSchema.safeParse({ name: 'my-topic', partitions: 0 })
    expect(result.success).toBe(false)
  })

  it('rejects non-integer partitions', () => {
    const result = createTopicSchema.safeParse({ name: 'my-topic', partitions: 1.5 })
    expect(result.success).toBe(false)
  })

  it('rejects retention_hours = 0', () => {
    const result = createTopicSchema.safeParse({ name: 'my-topic', retention_hours: 0 })
    expect(result.success).toBe(false)
  })

  it('rejects non-integer retention_hours', () => {
    const result = createTopicSchema.safeParse({ name: 'my-topic', retention_hours: 2.5 })
    expect(result.success).toBe(false)
  })

  it('rejects an invalid name', () => {
    const result = createTopicSchema.safeParse({ name: 'Invalid_Name' })
    expect(result.success).toBe(false)
  })

  it('rejects missing name', () => {
    const result = createTopicSchema.safeParse({ partitions: 1 })
    expect(result.success).toBe(false)
  })
})
