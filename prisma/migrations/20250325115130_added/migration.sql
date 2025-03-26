/*
  Warnings:

  - You are about to drop the column `created_at` on the `User` table. All the data in the column will be lost.
  - You are about to drop the column `is_verified` on the `User` table. All the data in the column will be lost.
  - You are about to drop the column `otpCreatedAt` on the `User` table. All the data in the column will be lost.
  - You are about to drop the column `otpRetryCount` on the `User` table. All the data in the column will be lost.
  - You are about to drop the column `verificationCode` on the `User` table. All the data in the column will be lost.

*/
-- AlterTable
ALTER TABLE "User" DROP COLUMN "created_at",
DROP COLUMN "is_verified",
DROP COLUMN "otpCreatedAt",
DROP COLUMN "otpRetryCount",
DROP COLUMN "verificationCode";
