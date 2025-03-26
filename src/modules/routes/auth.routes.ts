import express from 'express';
import { authController } from '../authentication/user.controller';
import { requireAuth, validate } from '../../middlewares/index';
import { authValidation } from '../authentication/user.validation';

const authRoutes = express.Router();

/**
 * @swagger
 * /auth/register:
 *   post:
 *     summary: Register a new user
 *     tags: [Auth]
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             type: object
 *             properties:
 *               firstName:
 *                 type: string
 *                 example: John
 *               lastName:
 *                 type: string
 *                 example: Doe
 *               email:
 *                 type: string
 *                 example: user@example.com
 *               password:
 *                 type: string
 *                 example: StrongPass123!
 *     responses:
 *       201:
 *         description: User registered successfully
 *       400:
 *         $ref: '#/components/schemas/ErrorResponse'
 */
authRoutes.post(
  '/register',
  validate(authValidation.createUserSchema),
  authController.registerUser
);

/**
 * @swagger
 * /auth/verify-account:
 *   post:
 *     summary: Verify user account with OTP
 *     tags: [Auth]
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             type: object
 *             properties:
 *               email:
 *                 type: string
 *                 example: user@example.com
 *               verificationCode:
 *                 type: string
 *                 example: "1234"
 *     responses:
 *       200:
 *         description: Account verified successfully
 *       400:
 *         $ref: '#/components/schemas/ErrorResponse'
 */
// authRoutes.post(
//   '/verify-account',
//   validate(authValidation.verifySchema),
//   authController.verifyAccount
// );


/**
 * @swagger
 * /auth/login:
 *   post:
 *     summary: User login
 *     description: Authenticates a user and returns access & refresh tokens.
 *     tags: [Auth]
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             type: object
 *             required:
 *               - email
 *               - password
 *             properties:
 *               email:
 *                 type: string
 *                 format: email
 *                 example: user@example.com
 *               password:
 *                 type: string
 *                 format: password
 *                 example: P@ssw0rd!
 *     responses:
 *       200:
 *         description: Login successful, returns access & refresh tokens
 *         content:
 *           application/json:
 *             schema:
 *               type: object
 *               properties:
 *                 accessToken:
 *                   type: string
 *                   example: "eyJhbGciOiJIUzI1NiIsInR5c..."
 *                 refreshToken:
 *                   type: string
 *                   example: "dGhpc0lzQVRva2Vu..."
 *       400:
 *         description: Invalid input data
 *       401:
 *         description: Invalid credentials
 *       500:
 *         description: Server error
 */
authRoutes.post(
  '/login',
  validate(authValidation.loginSchema),
  authController.loginUser
);


/**
 * @swagger
 * /auth/resend-otp:
 *   post:
 *     summary: Resend OTP for account verification
 *     tags: [Auth]
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             type: object
 *             properties:
 *               email:
 *                 type: string
 *                 example: user@example.com
 *     responses:
 *       200:
 *         description: OTP sent successfully
 *       400:
 *         $ref: '#/components/schemas/ErrorResponse'
 */
// authRoutes.post(
//   '/resend-otp',
//   validate(authValidation.resendOtpSchema),
//   authController.resendOtp
// );


/**
 * @swagger
 * /auth/change-password:
 *   put:
 *     summary: Change user password
 *     tags: [Auth]
 *     security:
 *       - BearerAuth: []
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             type: object
 *             properties:
 *               oldPassword:
 *                 type: string
 *                 example: OldPass123!
 *               newPassword:
 *                 type: string
 *                 example: NewPass123!
 *               confirmNewPassword:
 *                 type: string
 *                 example: NewPass123!
 *     responses:
 *       200:
 *         description: Password changed successfully
 *       400:
 *         $ref: '#/components/schemas/ErrorResponse'
 */
authRoutes.put(
  '/change-password',
  requireAuth,
  validate(authValidation.passwordChangeSchema),
  authController.changePasswordUser
);


/**
 * @swagger
 * /auth/forgot-password:
 *   post:
 *     summary: Request password reset link
 *     tags: [Auth]
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             type: object
 *             properties:
 *               email:
 *                 type: string
 *                 example: user@example.com
 *     responses:
 *       200:
 *         description: Password reset link sent
 *       400:
 *         $ref: '#/components/schemas/ErrorResponse'
 */
authRoutes.post(
  '/forgot-password',
  validate(authValidation.forgotPasswordSchema),
  authController.forgotPasswordUser
);

/**
 * @swagger
 * /auth/reset-password:
 *   put:
 *     summary: Reset user password using token
 *     tags: [Auth]
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             type: object
 *             properties:
 *               token:
 *                 type: string
 *                 example: "4576"
 *               newPassword:
 *                 type: string
 *                 example: NewPass123!
 *     responses:
 *       200:
 *         description: Password reset successful
 *       400:
 *         $ref: '#/components/schemas/ErrorResponse'
 */
// authRoutes.put(
//   '/reset-password',
//   validate(authValidation.resetPasswordSchema),
//   authController.resetPasswordUser
// );


export { authRoutes };
