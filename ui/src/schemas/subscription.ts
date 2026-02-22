import { z } from 'zod'

export const subscriptionNameSchema = z.string().regex(/^[a-z][a-z0-9-]{2,127}$/, {
  message:
    'Subscription name must start with a lowercase letter, be 3–128 characters long, and contain only lowercase letters, digits, and hyphens',
})

const filterEntrySchema = z
  .string()
  .min(1, { message: 'Filter keys and values must not be empty' })
  .max(64, { message: 'Filter keys and values must not exceed 64 characters' })

export const filterSchema = z
  .record(filterEntrySchema, filterEntrySchema)
  .refine((obj) => Object.keys(obj).length <= 10, {
    message: 'Filter must not have more than 10 entries',
  })

const targetEndpointSchema = z
  .string()
  .regex(/^grpcs?:\/\//, { message: 'Target endpoint must start with grpc:// or grpcs://' })

const retryMaxAttemptsSchema = z
  .number()
  .int({ message: 'retry_max_attempts must be an integer' })
  .min(1, { message: 'retry_max_attempts must be at least 1' })
  .max(20, { message: 'retry_max_attempts must be at most 20' })

const retryInitialBackoffMsSchema = z
  .number()
  .int({ message: 'retry_initial_backoff_ms must be an integer' })
  .min(100, { message: 'retry_initial_backoff_ms must be at least 100' })
  .max(60000, { message: 'retry_initial_backoff_ms must be at most 60000' })

const retryMaxBackoffMsSchema = z
  .number()
  .int({ message: 'retry_max_backoff_ms must be an integer' })
  .min(100, { message: 'retry_max_backoff_ms must be at least 100' })
  .max(300000, { message: 'retry_max_backoff_ms must be at most 300000' })

const retryBackoffMultiplierSchema = z
  .number()
  .min(1.0, { message: 'retry_backoff_multiplier must be at least 1.0' })
  .max(10.0, { message: 'retry_backoff_multiplier must be at most 10.0' })

export const createSubscriptionSchema = z
  .object({
    name: subscriptionNameSchema,
    topic_id: z.string().min(1, { message: 'topic_id is required' }),
    filter: filterSchema.optional(),
    target_endpoint: targetEndpointSchema,
    target_method: z.string().min(1, { message: 'target_method is required' }),
    retry_max_attempts: retryMaxAttemptsSchema.optional(),
    retry_initial_backoff_ms: retryInitialBackoffMsSchema.optional(),
    retry_max_backoff_ms: retryMaxBackoffMsSchema.optional(),
    retry_backoff_multiplier: retryBackoffMultiplierSchema.optional(),
    dlq_enabled: z.boolean().optional(),
    enabled: z.boolean().optional(),
  })
  .superRefine((data, ctx) => {
    const initial = data.retry_initial_backoff_ms
    const max = data.retry_max_backoff_ms
    if (initial !== undefined && max !== undefined && max < initial) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['retry_max_backoff_ms'],
        message: 'retry_max_backoff_ms must be greater than or equal to retry_initial_backoff_ms',
      })
    }
  })

export const updateSubscriptionSchema = z
  .object({
    filter: filterSchema.optional(),
    target_endpoint: targetEndpointSchema.optional(),
    target_method: z.string().min(1, { message: 'target_method must not be empty' }).optional(),
    retry_max_attempts: retryMaxAttemptsSchema.optional(),
    retry_initial_backoff_ms: retryInitialBackoffMsSchema.optional(),
    retry_max_backoff_ms: retryMaxBackoffMsSchema.optional(),
    retry_backoff_multiplier: retryBackoffMultiplierSchema.optional(),
    dlq_enabled: z.boolean().optional(),
    enabled: z.boolean().optional(),
  })
  .superRefine((data, ctx) => {
    const initial = data.retry_initial_backoff_ms
    const max = data.retry_max_backoff_ms
    if (initial !== undefined && max !== undefined && max < initial) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['retry_max_backoff_ms'],
        message: 'retry_max_backoff_ms must be greater than or equal to retry_initial_backoff_ms',
      })
    }
  })

export type CreateSubscriptionInput = z.infer<typeof createSubscriptionSchema>
export type UpdateSubscriptionInput = z.infer<typeof updateSubscriptionSchema>
