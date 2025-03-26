import { z } from 'zod';


const passwordValidation = z
  .string()
  .min(8, 'Password must be at least 8 characters long')
  .regex(/[A-Z]/, 'Password must contain at least one uppercase letter')
  .regex(/[0-9]/, 'Password must contain at least one number')
  .regex(/[^A-Za-z0-9]/, 'Password must contain at least one special character');


  const phoneNumberValidation = z
  .string()
  .length(11, 'Phone number must be exactly 11 digits')
  .regex(/^\d+$/, 'Phone number must contain only digits');


// Create User Schema
const createUserSchema = z.object({
  firstName: z.string().min(1, 'First name is required'),
  lastName: z.string().min(1, 'Last name is required'),
  phoneNumber: phoneNumberValidation,
  email: z.string().email('Invalid email address'),
  password: passwordValidation,
})

// Login Schema
const loginSchema = z.object({
  email: z.string().email('Invalid email address'),
  password: z.string().min(8, 'Password must be at least 8 characters long'),
})

const passwordChangeSchema = z.object({
  currentPassword: passwordValidation,
  newPassword: passwordValidation,
})

const verifySchema = z.object({
  email: z.string().email('Invalid email address'),
  verificationCode: z.string().length(4, 'OTP must be exactly 4 characters'),
});

const resendOtpSchema = z.object({
  email: z.string().email('Invalid email address'),
});

const forgotPasswordSchema = z.object({
  email: z.string().email('Invalid email address'),
});

const resetPasswordSchema = z.object({
  newPassword: passwordValidation,
  verificationCode: z.string().length(4, 'OTP must be exactly 4 characters'),
});




const profileUpdateSchema = z.object({
  firstName: z.string().min(1, 'First name is required').optional(),
  lastName: z.string().min(1, 'Last name is required').optional(),
  phoneNumber: z.string().min(11, 'Phone number must be at least 10 digits').optional(),
  email: z.string().email('Invalid email address').optional(),
})

export const authValidation = {
  createUserSchema,
  loginSchema,
  passwordChangeSchema,
  verifySchema,
  resendOtpSchema,
  forgotPasswordSchema,
  resetPasswordSchema,
  profileUpdateSchema
};
