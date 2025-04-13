import jwt from 'jsonwebtoken';
import { config } from '../config';
import { ITokenPayload } from '../modules/authentication/user.interface';

export const generateAccessToken = (payload: ITokenPayload): string => {
  return jwt.sign({ payload }, config.JWT_ACCESS_SECRET, {
    expiresIn: '30m',
    algorithm: 'HS256',
  });
};

export const verifyAccessToken = (token: string): ITokenPayload => {
  const decoded = jwt.verify(token, config.JWT_ACCESS_SECRET) as {
    payload: ITokenPayload;
  };
  return decoded.payload;
};

export const generateRefreshToken = (payload: ITokenPayload): string => {
  return jwt.sign({ payload }, config.JWT_REFRESH_SECRET, { expiresIn: '1h' });
};

export const verifyRefreshToken = (token: string): ITokenPayload => {
  return jwt.verify(token, config.JWT_REFRESH_SECRET) as ITokenPayload;
};
