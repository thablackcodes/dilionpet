import bcrypt from 'bcrypt';

const SALT_ROUNDS = 10;

export const hashPassword = async (password: string): Promise<string> => {
  return bcrypt.hash(password, SALT_ROUNDS);
};

export const comparePassword = async (password: string, hashedPassword: string): Promise<boolean> => {
  return bcrypt.compare(password, hashedPassword);
};


export const hashPin = async(transactionPin: string): Promise<string> => {
  return bcrypt.hash(transactionPin, SALT_ROUNDS);
}

export const comparePin = async(transactionPin: string, hashedPin: string): Promise<boolean> => {
  return bcrypt.compare(transactionPin, hashedPin);
}