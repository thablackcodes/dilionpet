import { OrderStatusEnum } from "@prisma/client";
import { z } from "zod";


// Schema for creating an order
 const createOrderSchema = z.object({
  order_items: z.array(
    z.object({
      product_id: z.string(),
      quantity: z.number().int().positive(),
    })
  ),
});


const updateStatusSchema = z.object({
  status: z.nativeEnum(OrderStatusEnum)
})

export const orderValidation = {
    createOrderSchema,
    updateStatusSchema
}