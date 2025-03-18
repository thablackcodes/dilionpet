import { z } from 'zod';
import dotenv from 'dotenv';
import path from 'path';

dotenv.config({ path: path.resolve(__dirname, '../../.env') });

const configSchema = z.object({
  PORT: z.coerce.number().default(5001),
  DATABASE_URL: z.string(),
  env: z.string(),
  JWT_ACCESS_SECRET: z.string(),
  JWT_REFRESH_SECRET: z.string(),
  LENHUB_ID: z.string(),
  LENHUB_API_KEY: z.string(),
  SENDER_ID: z.string(),
//   SMTP_HOST: z.string(),
//   SMTP_PORT: z.coerce.number(),
//   SMTP_USER: z.string(),
//   SMTP_PASS: z.string(),
//   CLIENT_ID: z.string(),
//   PRIVATE_KEY: z.string(),
//   ACCOUNT_ID: z.string(),
//   STRIPE_SECRET_KEY: z.string(),
//   STRIPE_WEBHOOK_SECRET: z.string(),
});

if (
  process.env.NODE_ENV &&
  !['production', 'development', 'test'].includes(process.env.NODE_ENV)
) {
  throw new Error(
    "Invalid NODE_ENV value. Allowed values are 'production', 'development', or 'test'."
  );
}

const config = configSchema.parse(process.env);

export { config };
