import { Request, Response, NextFunction } from 'express';
import { verifyAccessToken } from '../utils/tokens';
import { ITokenPayload } from '../modules/authentication/user.interface';
import { logger } from '../config';
import httpStatus from 'http-status';
import { PrismaClient } from '@prisma/client';
import { TokenExpiredError } from 'jsonwebtoken';
const prisma = new PrismaClient();



export interface AuthenticatedRequest extends Request {
  token: string | ITokenPayload;
}

export const requireAuth = async (
  req: AuthenticatedRequest,
  res: Response,
  next: NextFunction
): Promise<void> => {
  try {
    let token = req.cookies.accessToken;
  
    if (!token) {
         token = req.header('Authorization')?.replace('Bearer ', '');
       }

    if (!token) {
      logger.warn('No token provided');
      res.status(httpStatus.UNAUTHORIZED).json({ error: 'Unauthorized: No token provided' });
      return 
    }

    let payload: ITokenPayload;

    try {
      payload = verifyAccessToken(token) as ITokenPayload;
    } catch (err) {
      if (err instanceof TokenExpiredError) {
        logger.warn('JWT expired');
        res.status(httpStatus.UNAUTHORIZED).json({ error: 'Unauthorized: Token expired. Please log in again.' });
        return;
      }
      logger.error('Invalid token', err);
      res.status(httpStatus.UNAUTHORIZED).json({ error: 'Unauthorized: Invalid token' });
      return;
    }

    if (!payload.id) {
      logger.warn('Invalid token payload');
      res.status(httpStatus.UNAUTHORIZED).json({ error: 'Unauthorized: Invalid token' });
      return;
    }

    
    const user = await prisma.user.findUnique({
      where: { id: payload.id },
      select: { id: true, email: true, first_name: true, last_name: true, role: true },
    });

    if (!user) {
      logger.warn('User not found');
      res.status(httpStatus.UNAUTHORIZED).json({ error: 'Unauthorized: User not found' });
      return;
    }

    req.user = {
      id: user.id,
      email: user.email,
      name: `${user.first_name} ${user.last_name}`,
      role: user.role,
    };

    logger.info(`✅ Token verified successfully for user ${user.id}`);
    return next();
  } catch (error) {
    logger.error('Authentication failed', error);
    res.status(httpStatus.BAD_REQUEST).send('Please authenticate');
    return next(error);
  }
};

export const requireAdmin = (
  req: AuthenticatedRequest,
  res: Response,
  next: NextFunction
): void => {
  if (!req.user || req.user.role !== 'admin') {
    res.status(httpStatus.FORBIDDEN).json({ error: 'Access denied. Admins only' });
    return;
  }

  next();
};
