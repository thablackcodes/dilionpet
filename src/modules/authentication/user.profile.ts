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
    },
  });
  if (!user) {
    throw new ApiError(httpStatus.NOT_FOUND, 'User not found');
  }
  res.json(user);
  logger.info(`Retrieved user profile for ID: ${userId}`);
});



const updateProfile = Asyncly(async (req: Request, res: Response) => {
  try {
    const userId = req.user?.id;

    const data = authValidation.profileUpdateSchema.parse(req.body);

    const existingUser = await prisma.user.findUnique({
      where: { id: userId },
    });
    if (!existingUser) {
      throw new ApiError(httpStatus.BAD_REQUEST, "User not found");
    }

    const updateData = {
      ...(data.firstName && { first_name: data.firstName }),
      ...(data.lastName && { last_name: data.lastName }),
      ...(data.phoneNumber && { phone_number: data.phoneNumber }),
      ...(data.email && { email: data.email }),
    };

    const updatedUser = await prisma.user.update({
      where: { id: userId },
      data: updateData,
    });

    res.status(httpStatus.OK).json({
      message: "Profile updated successfully",
      user: {
        id: updatedUser.id,
        first_name: updatedUser.first_name,
        last_name: updatedUser.last_name,
        phone_number: updatedUser.phone_number,
        email: updatedUser.email,
      },
    });

    logger.info(`User profile updated successfully for user ${userId}`);
  } catch (error) {
    logger.error(`Error updating profile for user ${req.user.id}:`, error);
    res.status(httpStatus.INTERNAL_SERVER_ERROR).json(error);
  }
});



export const userController = {
  getUserProfile,
  updateProfile,
};