


import httpStatus from 'http-status';
import { config } from '../config';


export class ApiError extends Error {
  statusCode: number;
  isOperational: boolean;
  details?: any; // Additional error details (e.g., validation errors)
  validation: boolean; 

  constructor(
    statusCode: number = httpStatus.INTERNAL_SERVER_ERROR,
    message: string = 'Something went wrong',
    isOperational: boolean = true,
    details?: any,
    validation: boolean = false,
    stack: string = ''
  ) {
    super(message);

    // Set properties
    this.statusCode = statusCode;
    this.isOperational = isOperational;
    this.details = details;
    this.validation = validation;

    // Parse message if it's a validation error
    if (validation && typeof message === 'string') {
      try {
        this.message = JSON.parse(message);
      } catch (error) {
        this.message = message; 
      }
    }

    // Capture stack trace (if not provided)
    if (stack) {
      this.stack = stack;
    } else {
      Error.captureStackTrace(this, this.constructor);
    }
  }

  /**
   * Convert the error to a JSON response object.
   * @returns {Object} 
   */
  toJSON(): object {
    return {
      status: this.statusCode,
      message: this.message,
      isOperational: this.isOperational,
      details: this.details, 
      stack: config.env === 'development' ? this.stack : undefined, 
    };
  }
}