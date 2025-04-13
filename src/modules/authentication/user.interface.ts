import { PrismaClient, User } from '@prisma/client';

export interface ExtendedUser extends User {
  id: string;
  first_name: string;
  last_name: string;
  phone_number: string;
  email: string;
  password: string;
  is_active: boolean;
  createdAt: Date;
}



export interface ITokenPayload {
  id: string;
  email: string;
  name: string;
  role?:string
}


