import { PrismaClient } from "@prisma/client";
import { Asyncly, ApiError } from "../../middlewares";
import { logger } from "../../config";
import httpStatus from "http-status";
import { authValidation } from "./user.validation";
import { ExtendedUser, ITokenPayload } from "./user.interface";
import { Request, Response } from "express";
import {
  hashPassword,
  comparePassword,
  generateAccessToken,
  generateRefreshToken,
  EmailService,
} from "../../utils";

const prisma = new PrismaClient();

const registerUser = Asyncly(async (req, res) => {
  try {
    logger.info("Registering user");
    const data = authValidation.createUserSchema.parse(req.body);

    // Check if user already exists
    const existingUser = await prisma.user.findFirst({
      where: {
        OR: [{ email: data.email }, { phone_number: data.phoneNumber }],
      },
    });

    if (existingUser) {
      throw new ApiError(
        httpStatus.BAD_REQUEST,
        "phone number or email already exists"
      );
    }

    // Hash password
    const hashedPassword = await hashPassword(data.password);
    logger.info("Password hashed successfully");

    // Create new user
    const user: ExtendedUser = await prisma.user.create({
      data: {
        first_name: data.firstName,
        last_name: data.lastName,
        phone_number: data.phoneNumber,
        email: data.email,
        password: hashedPassword,
        is_active: true,
        createdAt: new Date(),
      },
    });

    logger.info("User created successfully");

    // Return success response
    res.status(httpStatus.CREATED).json({
      message: "User registered successfully.",
      user,
    });
    logger.info(`User registered successfully with ID: ${user.id}`);
  } catch (error) {
    logger.error("Error registering user", error);
    res.status(httpStatus.BAD_REQUEST).json({ error });
  }
});

const loginUser = Asyncly(async (req, res) => {
  try {
    logger.info("Logging in user");
    const data = authValidation.loginSchema.parse(req.body);

    const user = await prisma.user.findUnique({
      where: { email: data.email },
    });

    if (!user) {
      throw new ApiError(httpStatus.NOT_FOUND, "User not found");
    }

    if (!user.is_active) {
      throw new ApiError(
        httpStatus.UNAUTHORIZED,
        "Account is blocked, please contact support"
      );
    }

    const isValidPassword = await comparePassword(data.password, user.password);

    if (!isValidPassword) {
      throw new ApiError(httpStatus.UNAUTHORIZED, "Invalid email or password");
    }
    const tokenPayload: ITokenPayload = {
      id: user.id,
      email: user.email,
      name: `${user.first_name} ${user.last_name}`,
      role: user.role
    };
    const accessToken = generateAccessToken(tokenPayload);
    const refreshToken = generateRefreshToken(tokenPayload);
    // Set cookies
        res.cookie('accessToken', accessToken, {
          httpOnly: true, 
          secure: true,   
          sameSite: 'Strict',
          maxAge: 30 * 60 * 1000, 
        });
    
        res.cookie('refreshToken', refreshToken, {
          httpOnly: true,
          secure: true,
          sameSite: 'Strict',
          maxAge: 60 * 60 * 1000, 
        });

    res.json({
      message: "Logged in successfully",
      user: {
        id: user.id,
        first_name: user.first_name,
        last_name: user.last_name,
        phone_number: user.phone_number,
        email: user.email,
        is_active: user.is_active,
        role: user.role,
        accessToken,
        refreshToken,
      },
    });
    logger.info(`User logged in successfully with ID: ${user.id}`);
    res.status(httpStatus.OK).json({
      message: `User logged in successfully with ID: ${user.id}`,
    });
  } catch (error) {
    logger.error("Error logging in user", error);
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
      throw new ApiError(httpStatus.NOT_FOUND, "User not found.");
    }

    res.status(httpStatus.OK).json({
      message: "OTP sent successfully. Please check your email.",
    });
  } catch (error) {
    logger.error("Error resending OTP", error);
    res.status(httpStatus.BAD_REQUEST).json({ error });
  }
});

// const resetPasswordUser = Asyncly(async (req, res) => {
//   const data = authValidation.resetPasswordSchema.parse(req.body);

//   if (!data.verificationCode) {
//     throw new ApiError(httpStatus.BAD_REQUEST, "Verification code is required");
//   }
//   const user = await prisma.user.findFirst({
//     where: {
//       verificationCode: data.verificationCode,
//     },
//   });

//   if (!user) {
//     throw new ApiError(
//       httpStatus.NOT_FOUND,
//       "Verification code not found or expired."
//     );
//   }
//   if (!user.is_verified) {
//     throw new ApiError(
//       httpStatus.UNAUTHORIZED,
//       "Please verify your account before resetting password"
//     );
//   }

//   const hashedPassword = await hashPassword(data.newPassword);
//   const tokenPayload: ITokenPayload = {
//     id: user.id,
//     email: user.email,
//     name: `${user.first_name} ${user.last_name}`,
//   };
//   const accessToken = generateAccessToken(tokenPayload);
//   const refreshToken = generateRefreshToken(tokenPayload);

//   res.status(httpStatus.OK).json({
//     message: "Password reset successful",
//     accessToken,
//     refreshToken,
//   });
//   logger.info(`Password reset successful for user ID: ${user.id}`);
// });



const changePasswordUser = Asyncly(async (req: Request, res: Response) => {
  const userId = req.user?.id;
  const data = authValidation.passwordChangeSchema.parse(req.body);

  const user = await prisma.user.findUnique({
    where: { id: userId },
  });

  if (!user) {
    throw new ApiError(httpStatus.NOT_FOUND, "User not found");
  }

  const isPasswordValid = await comparePassword(
    data.currentPassword,
    user.password
  );

  if (!isPasswordValid) {
    throw new ApiError(httpStatus.UNAUTHORIZED, "Invalid current password");
  }

  if (data.currentPassword === data.newPassword) {
    throw new ApiError(
      httpStatus.BAD_REQUEST,
      "New password cannot be the same as current password"
    );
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
    message: "Password changed successfully",
    accessToken: accessToken,
    refreshToken: refreshToken,
  });
});

export const authController = {
  registerUser,
  loginUser,
  changePasswordUser,
  forgotPasswordUser,
  // resetPasswordUser,
};
