import { PrismaClient} from '@prisma/client';
import { Asyncly, ApiError } from '../../middlewares';
import { logger } from '../../config';
import httpStatus from 'http-status';
import { authValidation } from './user.validation';
import { ExtendedUser, ITokenPayload,SetTransactionPin} from './user.interface';
import { Request, Response } from 'express';
import {
  hashPassword,
  comparePassword,
  generateAccessToken,
  generateRefreshToken,
 EmailService
} from '../../utils';
import { OTP_EXPIRY_TIME,
   MAX_OTP_RETRIES, } from './constants';



const prisma = new PrismaClient();




const registerUser = Asyncly(async (req, res) => {
  try {
    logger.info('Registering user');
    const data = authValidation.createUserSchema.parse(req.body);

    // Check if user already exists
    const existingUser = await prisma.user.findFirst({
      where: {
        OR: [{ email: data.email }, { phone_number: data.phoneNumber }],
      },
    });

    if (existingUser) {
      throw new ApiError(httpStatus.BAD_REQUEST, 'phone number or email already exists');
    }

    // Hash password
    const hashedPassword = await hashPassword(data.password);
    logger.info('Password hashed successfully');


    // Create new user
    const user:ExtendedUser = await prisma.user.create({ 
      data: {
        first_name: data.firstName,
        last_name: data.lastName,
        phone_number: data.phoneNumber,
        email: data.email,
        password: hashedPassword,
        is_active: true,
        is_verified: false,
        createdAt: new Date(),
      },
    });

    logger.info('User created successfully');



    



    

    // Generate and send OTP
    const otpResponse = await EmailService.sendOtp(data.email);
    logger.info('OTP generated and sent successfully');

    if (!otpResponse.success || !otpResponse.otp) {
      logger.error('OTP Response is missing token:', otpResponse);
      throw new ApiError(
        httpStatus.INTERNAL_SERVER_ERROR,
        'Failed to generate or send OTP'
      );
    }
    logger.info(`OTP sent to ${user.email}`);

    // Update user with verificationCode and otpCreatedAt
    const updatedUser = await prisma.user.update({
      where: { id: user.id },
      data: {
        verificationCode: otpResponse.otp,
        otpCreatedAt: new Date(),
      },
    });

 

    // Return success response
    res.status(httpStatus.CREATED).json({
      message:
        'User registered successfully. Please verify your account with the OTP sent to your mail.',
      user: updatedUser,
    });
    logger.info(`User registered successfully with ID: ${user.id}`);
  } catch (error) {
    logger.error('Error registering user', error);
    res.status(httpStatus.BAD_REQUEST).json({ error });
  }
});





const verifyAccount = Asyncly(async (req:Request, res:Response) => {
  try {
    logger.info('Verifying user account');
    const data = authValidation.verifySchema.parse(req.body);

    if (!data.verificationCode) {
      throw new ApiError(
        httpStatus.BAD_REQUEST,
        'Verification code is required'
      );
    }

    const user = await prisma.user.findFirst({
      where: { email: data.email },
    });
    logger.info('Retrieved User:', user);
    if (!user) {
      throw new ApiError(httpStatus.NOT_FOUND, 'User not found');
    }

    if (!data.verificationCode) {
      throw new ApiError(
        httpStatus.BAD_REQUEST,
        'Verification code is required'
      );
    }

    if (user.verificationCode !== data.verificationCode) {
      throw new ApiError(httpStatus.CONFLICT, 'Invalid verification code');
    }

    if (user.is_verified) {
      throw new ApiError(httpStatus.CONFLICT, 'User already verified');
    }

    const currentTime = Date.now();

    if (!user.otpCreatedAt) {
      throw new ApiError(httpStatus.UNAUTHORIZED, 'OTP is missing.');
    }

    const otpCreatedAt = new Date(user.otpCreatedAt).getTime();

    if (currentTime - otpCreatedAt > OTP_EXPIRY_TIME) {
      throw new ApiError(
        httpStatus.UNAUTHORIZED,
        'OTP has expired. Please request a new one.'
      );
    }

    if (user.verificationCode !== data.verificationCode) {
      throw new ApiError(httpStatus.CONFLICT, 'Invalid verification code');
    }

    await prisma.user.update({
      where: { id: user.id },
      data: { is_verified: true, verificationCode: null, otpCreatedAt: null },
    });

    res.status(httpStatus.OK).json({ message: 'User verified successfully' });
    logger.info(`User verified successfully with ID: ${user.id}`);
  } catch (error) {
    logger.error('Error verifying user account', error);
    res.status(httpStatus.BAD_REQUEST).json({ error });
  }
});


const resendOtp = Asyncly(async (req, res) => {
  try {
    logger.info('Resending OTP');
    const data = authValidation.resendOtpSchema.parse(req.body);

    // Find the user by email
    const user = await prisma.user.findUnique({
      where: { email: data.email },
    });

    if (!user) {
      throw new ApiError(httpStatus.NOT_FOUND, 'User not found');
    }

    if (user.is_verified) {
      throw new ApiError(httpStatus.CONFLICT, 'User already verified');
    }

    const currentTime = Date.now();
    const otpCreatedAt = user.otpCreatedAt
      ? new Date(user.otpCreatedAt).getTime()
      : 0;

    // Ensure the previous OTP has expired before sending a new one
    if (currentTime - otpCreatedAt < OTP_EXPIRY_TIME) {
      throw new ApiError(
        httpStatus.BAD_REQUEST,
        'Please wait for 10 minutes before requesting a new OTP.'
      );
    }

    // Ensure the user has not exceeded the retry limit
    if (user.otpRetryCount >= MAX_OTP_RETRIES) {
      throw new ApiError(
        httpStatus.TOO_MANY_REQUESTS,
        'OTP request limit exceeded. Please try again later.'
      );
    }

    // Send a new OTP
    const otpResponse = await EmailService.sendOtp(data.email);
    if (!otpResponse.success) {
      throw new ApiError(
        httpStatus.INTERNAL_SERVER_ERROR,
        'Failed to send OTP'
      );
    }
    logger.info(`Reset password OTP sent to ${user.email}`);

    // Update the OTP, timestamp, and retry count in the database
    await prisma.user.update({
      where: { id: user.id },
      data: {
        verificationCode: otpResponse.otp,
        otpCreatedAt: new Date(),
        otpRetryCount: (user.otpRetryCount ?? 0) + 1,
      },
    });

    res.status(httpStatus.OK).json({
      message: 'New OTP sent successfully. Please check your mail.',
    });

    logger.info(`New OTP sent to ${data.email}`);
  } catch (error) {
    logger.error('Error resending OTP', error);
    res.status(httpStatus.BAD_REQUEST).json({ error });
  }
});





const loginUser = Asyncly(async (req, res) => {
  try {
    logger.info('Logging in user');
    const data = authValidation.loginSchema.parse(req.body);

    const user = await prisma.user.findUnique({
      where: { email: data.email },
    });

    if (!user) {
      throw new ApiError(httpStatus.NOT_FOUND, 'User not found');
    }


    if(!user.is_active){
      throw new ApiError(httpStatus.UNAUTHORIZED, 'Account is blocked, please contact support');
    }


    if (!user.is_verified) {
      throw new ApiError(
        httpStatus.UNAUTHORIZED,
        'Please verify your account before logging in'
      );
    }

    const isValidPassword = await comparePassword(data.password, user.password);

    if (!isValidPassword) {
      throw new ApiError(httpStatus.UNAUTHORIZED, 'Invalid email or password');
    }
    const tokenPayload: ITokenPayload = {
      id: user.id,
      email: user.email,
      name: `${user.first_name} ${user.last_name}`,
    };
    const accessToken = generateAccessToken(tokenPayload);
    const refreshToken = generateRefreshToken(tokenPayload);

    res.json({
      message: 'Logged in successfully',
      user: {
        id: user.id,
        first_name: user.first_name,
        last_name: user.last_name,
        phone_number: user.phone_number,
        email: user.email,
        is_active: user.is_active,
        is_verified: user.is_verified,
        accessToken,
        refreshToken,
      },
    });
    logger.info(`User logged in successfully with ID: ${user.id}`);
    res.status(httpStatus.OK).json({
      message:`User logged in successfully with ID: ${user.id}`
    });
  } catch (error) {
    logger.error('Error logging in user', error);
    res.status(httpStatus.BAD_REQUEST).json({ error });
  }
});



const forgotPasswordUser = Asyncly(async (req, res) => {
  try {
    const data = authValidation.forgotPasswordSchema.parse(req.body);
    const user = await prisma.user.findUnique({
      where: { email: data.email },
    });

    if (!user) {
      throw new ApiError(httpStatus.NOT_FOUND, 'User not found.');
    }

   
    

    // Send a new OTP
    const otpResponse = await EmailService.sendOtp(data.email);
    if (!otpResponse.success) {
      throw new ApiError(
        httpStatus.INTERNAL_SERVER_ERROR,
        'Failed to send OTP.'
      );
    }
    logger.info(`OTP sent to ${user.email}`);

     // Check if the user has exceeded the OTP retry limit

    if (user.otpRetryCount >= MAX_OTP_RETRIES) {
        throw new ApiError(
          httpStatus.TOO_MANY_REQUESTS,
          'OTP request limit exceeded. Please contact support.'
        );
      }

    // Update the OTP, creation timestamp, and retry count in the database
    await prisma.user.update({
      where: { id: user.id },
      data: {
        verificationCode: otpResponse.otp,
        otpCreatedAt: new Date(),
        otpRetryCount: user.otpRetryCount + 1,
      },
    });

    res.status(httpStatus.OK).json({
      message: 'OTP sent successfully. Please check your email.',
    });
  } catch (error) {
    logger.error('Error resending OTP', error);
    res.status(httpStatus.BAD_REQUEST).json({ error });
  }
});

const resetPasswordUser = Asyncly(async (req, res) => {
  const data = authValidation.resetPasswordSchema.parse(req.body);

  if (!data.verificationCode) {
    throw new ApiError(httpStatus.BAD_REQUEST, 'Verification code is required');
  }
  const user = await prisma.user.findFirst({
    where: {
      verificationCode: data.verificationCode,
    },
  });

  if (!user) {
    throw new ApiError(
      httpStatus.NOT_FOUND,
      'Verification code not found or expired.'
    );
  }
  if (!user.is_verified) {
    throw new ApiError(
      httpStatus.UNAUTHORIZED,
      'Please verify your account before resetting password'
    );
  }



  const hashedPassword = await hashPassword(data.newPassword);
  await prisma.user.update({
    where: { id: user.id },
    data: {
      password: hashedPassword,
      verificationCode: null,
      otpCreatedAt: null,
      otpRetryCount: 0,
    },
  });
  const tokenPayload: ITokenPayload = {
    id: user.id,
    email: user.email,
    name: `${user.first_name} ${user.last_name}`,
  };
  const accessToken = generateAccessToken(tokenPayload);
  const refreshToken = generateRefreshToken(tokenPayload);

  res.status(httpStatus.OK).json({
    message: 'Password reset successful',
    accessToken,
    refreshToken,
  });
  logger.info(`Password reset successful for user ID: ${user.id}`);
});

const changePasswordUser = Asyncly(async (req:Request, res:Response) => {
  const userId = req.user?.id;
  const data = authValidation.passwordChangeSchema.parse(req.body);

  const user = await prisma.user.findUnique({
    where: { id: userId },
  });

  if (!user) {
    throw new ApiError(httpStatus.NOT_FOUND, 'User not found');
  }

  const isPasswordValid = await comparePassword(
    data.currentPassword,
    user.password
  );

  if (!isPasswordValid) {
    throw new ApiError(httpStatus.UNAUTHORIZED, 'Invalid current password');
  }
  
  if(data.currentPassword === data.newPassword){
    throw new ApiError(httpStatus.BAD_REQUEST, 'New password cannot be the same as current password');
  }

  const hashedNewPassword = await hashPassword(data.newPassword);
  await prisma.user.update({
    where: { id: userId },
    data: { password: hashedNewPassword },
  });

  const tokenPayload: ITokenPayload = {
    id: user.id,
    email: user.email,
    name: `${user.first_name} ${user.last_name}`,
  };
  const accessToken = generateAccessToken(tokenPayload);
  const refreshToken = generateRefreshToken(tokenPayload);

  res.status(httpStatus.OK).json({
    message: 'Password changed successfully',
    accessToken: accessToken,
    refreshToken: refreshToken
  });
});



export const authController = {
  registerUser,
  loginUser,
  changePasswordUser,
  verifyAccount,
  resendOtp,
  forgotPasswordUser,
  resetPasswordUser,
};
