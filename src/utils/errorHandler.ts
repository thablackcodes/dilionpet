import httpStatus from 'http-status';
import { config, logger } from '../config';
import { ApiError } from '../middlewares';
import { Request, Response, NextFunction } from 'express';
import { PrismaClientKnownRequestError, PrismaClientUnknownRequestError } from '@prisma/client/runtime/library';

/**
 * Converts errors into a standardized ApiError format.
 * @param err - The error object.
 * @param req - The Express request object.
 * @param res - The Express response object.
 * @param next - The Express next function.
 */
export const errorConverter = (
  err: any,
  req: Request,
  res: Response,
  next: NextFunction
) => {
  let error = err;

  // Handle Prisma errors
  if (err instanceof PrismaClientKnownRequestError) {
    // Known Prisma errors (e.g., unique constraint violation)
    switch (err.code) {
      case 'P2002':
        error = ApiError.badRequest('A user with this email or phone number already exists.', {
          target: err.meta?.target, // Include the field causing the conflict
        });
        break;
      case 'P2025':
        error = ApiError.notFound('The requested record was not found.', {
          model: err.meta?.model, // Include the model name
        });
        break;
      default:
        error = ApiError.internalServerError('A database error occurred. Please try again later.', {
          code: err.code, // Include the Prisma error code
        });
    }
  } else if (err instanceof PrismaClientUnknownRequestError) {
    // Unknown Prisma errors
    error = ApiError.internalServerError('An unexpected database error occurred. Please try again later.', {
      message: err.message, // Include the original error message
    });
  } else if (!(error instanceof ApiError)) {
    // Handle generic errors
    const statusCode = error.statusCode || httpStatus.INTERNAL_SERVER_ERROR;
    const message = error.message || httpStatus[statusCode];
    error = new ApiError(statusCode, message, false, err.details, false, err.stack);
  }

  next(error);
};

/**
 * Handles errors and sends a standardized response to the client.
 * @param err - The error object.
 * @param req - The Express request object.
 * @param res - The Express response object.
 * @param next - The Express next function.
 */
export const errorHandler = (
  err: ApiError,
  req: Request,
  res: Response,
  next: NextFunction
) => {
  let { statusCode, message } = err;

  // Hide detailed error messages in production for non-operational errors
  if (config.env !== 'development' && !err.isOperational) {
    statusCode = httpStatus.INTERNAL_SERVER_ERROR;
    message = httpStatus[httpStatus.INTERNAL_SERVER_ERROR];
  }

  // Log the error
  logger.error({
    statusCode,
    message,
    stack: config.env === 'development' ? err.stack : undefined,
    details: err.details,
  });

  // Send the response
  res.status(statusCode).json({
    status: statusCode,
    message,
    ...(config.env === 'development' && { stack: err.stack }),
    ...(err.details && { details: err.details }),
  });
};