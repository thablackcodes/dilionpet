import { z } from 'zod';

const passwordValidation = z
  .string()
  .min(8, 'Password must be at least 8 characters long')
  .regex(
    /^[A-Z][A-Za-z0-9!@#$%^&*()_+{}\[\]:;<>,.?/~`\-=|\\]*$/,
    'Password must start with a capital letter and contain only valid characters'
  )
  .regex(/[0-9]/, 'Password must contain at least one number')
  .regex(
    /[^A-Za-z0-9]/,
    'Password must contain at least one special character'
  );

// Create User Schema
const createUserSchema = z.object({
  firstName: z.string().min(1, 'First name is required'),
  lastName: z.string().min(1, 'Last name is required'),
  phoneNumber: z.string().min(11, 'Phone number must be at least 10 digits'),
  email: z.string().email('Invalid email address'),
  password: passwordValidation,
//   confirmPassword:passwordValidation,
// }).refine((data) => data.password === data.confirmPassword, {
//   message: 'Passwords do not match',
//   path: ['confirmPassword'],
})

// Login Schema
const loginSchema = z.object({
  email: z.string().email('Invalid email address'),
  password: z.string().min(8, 'Password must be at least 8 characters long'),
})

const passwordChangeSchema = z.object({
  currentPassword: passwordValidation,
  newPassword: passwordValidation,
  confirmNewPassword: passwordValidation
}).refine((data) => data.newPassword === data.confirmNewPassword,{
  message: 'Passwords do not match',
  path: ['confirmNewPassword'],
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
