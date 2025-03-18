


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

  /**
   * Create a bad request error (400).
   * @param {string} message
   * @param {any} details 
   * @returns {ApiError}
   */
  static badRequest(message: string, details?: any): ApiError {
    return new ApiError(httpStatus.BAD_REQUEST, message, true, details);
  }

  /**
   * Create an unauthorized error (401).
   * @param {string} message 
   * @param {any} details 
   * @returns {ApiError} 
   */
  static unauthorized(message: string, details?: any): ApiError {
    return new ApiError(httpStatus.UNAUTHORIZED, message, true, details);
  }

  /**
   * Create a forbidden error (403).
   * @param {string} message 
   * @param {any} details 
   * @returns {ApiError} 
   */
  static forbidden(message: string, details?: any): ApiError {
    return new ApiError(httpStatus.FORBIDDEN, message, true, details);
  }

  /**
   * Create a not found error (404).
   * @param {string} message 
   * @param {any} details 
   * @returns {ApiError} 
   */
  static notFound(message: string, details?: any): ApiError {
    return new ApiError(httpStatus.NOT_FOUND, message, true, details);
  }

  /**
   * Create a validation error (422).
   * @param {string} message 
   * @param {any} details 
   * @returns {ApiError}
   */
  static validationError(message: string, details?: any): ApiError {
    return new ApiError(httpStatus.UNPROCESSABLE_ENTITY, message, true, details, true);
  }

  /**
   * Create an internal server error (500).
   * @param {string} message 
   * @param {any} details
   * @returns {ApiError}
   */
  static internalServerError(message: string, details?: any):ApiError {
    return new ApiError(httpStatus.INTERNAL_SERVER_ERROR, message, false, details);
  }
}