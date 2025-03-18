import { PrismaClient, User } from '@prisma/client';

export interface ExtendedUser extends User {
  id: string;
  first_name: string;
  last_name: string;
  phone_number: string;
  email: string;
  password: string;
  is_active: boolean;
  is_verified: boolean;
  verificationCode: string | null;
  createdAt: Date;
  otpRetryCount: number;
  otpCreatedAt: Date;
}

export interface VerifyAccountBody {
  phone_number: string;
  verificationCode: string;
}

export interface ITokenPayload {
  id: string;
  email: string;
  name: string;
}

export interface SendOtpRequestBody {
  // message: string;
  email: string;
}

export interface SetTransactionPin{
  transactionPin: string;
  
}