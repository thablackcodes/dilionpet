import { Request, Response } from 'express';
import { PrismaClient, Prisma } from '@prisma/client';
import { Asyncly, ApiError } from '../../middlewares';
import { logger } from '../../config';
import httpStatus from 'http-status';
import { authValidation } from './user.validation';


const prisma = new PrismaClient();

const getUserProfile = Asyncly(async (req:Request, res:Response) => {
  const userId = req.user?.id;
 
  const user = await prisma.user.findUnique({
    where: {id: userId },
    select: {
      first_name: true,
      last_name: true,
      email: true,
      is_active: true,
      is_verified: true,
    },
  });
  if (!user) {
    throw new ApiError(httpStatus.NOT_FOUND, 'User not found');
  }
  res.json(user);
  logger.info(`Retrieved user profile for ID: ${userId}`);
});




const updateProfile = Asyncly(async (req:Request, res:Response) => {
  try {
    const userId = req.user?.id;
    const data = authValidation.profileUpdateSchema.parse(req.body);
    const user = await prisma.user.update({
      where: { id: userId },
      data,
    });

    res.status(httpStatus.OK).json({
      message: "Profile updated successfully",
      user: {
        id: user.id,
        first_name: user.first_name,
        last_name: user.last_name,
        phone_number: user.phone_number,
        email: user.email,
      }
    });
    logger.info(`User profile updated successfully for user ${userId}`);
  } catch (error) {
    logger.error(`Error updating profile for user ${req.user.id}:`, error);

    const statusCode = error instanceof ApiError ? error.statusCode : httpStatus.INTERNAL_SERVER_ERROR;
    res.status(statusCode).json({ error: error.message || "Internal server error" });
  }
});




export const userController = {
  getUserProfile,
  updateProfile,
};