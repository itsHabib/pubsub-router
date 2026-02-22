import { z } from 'zod'

export const topicNameSchema = z.string().regex(/^[a-z][a-z0-9-]{2,127}$/, {
  message:
    'Topic name must start with a lowercase letter, be 3–128 characters long, and contain only lowercase letters, digits, and hyphens',
})

export const createTopicSchema = z.object({
  name: topicNameSchema,
  partitions: z
    .number()
    .int({ message: 'Partitions must be an integer' })
    .min(1, { message: 'Partitions must be at least 1' })
    .optional(),
  retention_hours: z
    .number()
    .int({ message: 'Retention hours must be an integer' })
    .min(1, { message: 'Retention hours must be at least 1' })
    .optional(),
})

export type CreateTopicInput = z.infer<typeof createTopicSchema>
