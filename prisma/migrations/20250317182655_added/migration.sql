-- CreateEnum
CREATE TYPE "ProductStatusEnum" AS ENUM ('AVAILABLE', 'SOLD', 'OUT_OF_STOCK');

-- AlterTable
ALTER TABLE "Product" ADD COLUMN     "product_status" "ProductStatusEnum" NOT NULL DEFAULT 'AVAILABLE';
