import { optional, z } from "zod";
import { PetCategoryEnum,ProductStatusEnum } from "@prisma/client";

const createProductSchema = z.object({
  name: z.string(),
  description: z.string().optional(),
  price: z.number().positive(),
  quantity: z.number().int().nonnegative(),
  category: z.nativeEnum(PetCategoryEnum),
  product_status: z.nativeEnum(ProductStatusEnum)
});


const updateProductSchema = z.object({
  name: z.string().optional(),
  description: z.string().optional(),
  price: z.number().positive().optional(),
  quantity: z.number().int().nonnegative().optional(),
  category: z.nativeEnum(PetCategoryEnum).optional(),
  product_status: z.nativeEnum(ProductStatusEnum).optional()
});


export const productValidation = {
    createProductSchema,
    updateProductSchema,
}