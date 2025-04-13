import { Request, Response } from "express";
import { PrismaClient, PaymentStatusEnum } from "@prisma/client";
import { orderValidation } from "./orders.validations";
import httpStatus from "http-status";
import { ApiError, Asyncly } from "../../middlewares";
import {logger} from "../../config";


const prisma = new PrismaClient();

// Create an order
const createOrder = Asyncly(async (req: Request, res: Response) => {
    try {
        const userId = req.user?.id;
        

        // Validate the request data
        const data = orderValidation.createOrderSchema.parse(req.body)

        // Fetch the user
        const user = await prisma.user.findUnique({
            where: { id: userId },
        });

        if (!user) {
            throw new ApiError(httpStatus.NOT_FOUND, "User not found");
        }

        // Create the order
        const order = await prisma.order.create({
            data: {
                user_id: userId,
                payment_status: PaymentStatusEnum.UNPAID,
            },
        });
        logger.info(`Order created for user ${userId}`);

        // Process order items
        const orderItems = [];
        let totalAmount = 0;

        for (const item of data.order_items) {
            const product = await prisma.product.findUnique({
                where: { id: item.product_id },
            });

            if (!product) {
                throw new ApiError(httpStatus.NOT_FOUND, `Product with ID ${item.product_id} not found`);
            }

            const totalPrice = item.quantity * product.price;
            totalAmount += totalPrice;

            const orderItem = await prisma.orderItem.create({
                data: {
                    order_id: order.id,
                    product_id: item.product_id,
                    quantity: item.quantity,
                    price_per_item: product.price,
                    total_price: totalPrice,
                },
            });

            orderItems.push(orderItem);
        }
        logger.info(`Order items created for user ${userId} in order ${order.id}`);

        // Update the order's total amount
        await prisma.order.update({
            where: { id: order.id },
            data: { total_amount: totalAmount },
        });

        // Fetch the updated order with items
        const updatedOrder = await prisma.order.findUnique({
            where: { id: order.id },
            include: { items: true, user: true },
        });
        logger.info(`Order updated for user ${userId} in order ${order.id}`);

        return res.status(httpStatus.CREATED).json({
            order_id: updatedOrder.id,
            order_total_price: updatedOrder.total_amount,
            order_payment_status: updatedOrder.payment_status,
            customer_id: updatedOrder.user_id,
            user_phone_number: updatedOrder.user.phone_number,
            order_status: updatedOrder.status,
            placed_at: updatedOrder.placed_at.toISOString(),
            order_items: updatedOrder.items.map((item) => ({
                product_id: item.product_id,
                quantity: item.quantity,
                price_per_item: item.price_per_item,
                total_price: item.total_price,
            })),

        });
    } catch (error) {
        logger.error(`Error creating order for user ${req.user.id}: ${error.message}`);
        if (error instanceof ApiError) {
            return res.status(httpStatus.INTERNAL_SERVER_ERROR).json({ message: error.message });
        }
        return res.status(httpStatus.INTERNAL_SERVER_ERROR).json({ message: "Internal Server Error" });
    }
});


const getOrderById = Asyncly(async (req: Request, res: Response) => {
    try {
        const orderId = req.params.orderId;
        const userId = req.user?.id;

        const order = await prisma.order.findFirst({
            where: { id: orderId, user_id: userId },
            include: { items: true },
        });

        if (!order) {
            return res.status(httpStatus.NOT_FOUND).json({ message: "Order not found." });
        }

        return res.status(httpStatus.OK).json({ order });
    } catch (error) {
        logger.error(`Error fetching order for user ${req.user.id}: ${error.message}`);
        return res.status(httpStatus.INTERNAL_SERVER_ERROR).json({ message: "An unexpected error occurred." });
    }
});



  export const updateOrderStatus = Asyncly(async (req: Request, res: Response) => {
    try {
      const orderId = req.params.orderId;
      const data = orderValidation.updateStatusSchema.parse(req.body)
  
      const order = await prisma.order.update({
        where: { id: orderId },
        data: { status: data.status },
      });
  
      return res.status(200).json({
        message: "Order status updated successfully",
        order,
      });
    } catch (error) {
      logger.error("Error updating order status:", error);
      return res.status(500).json({ message: "An unexpected error occurred." });
    }
  });



 const getOrders = Asyncly(async (req: Request, res: Response) => {
    try {
        const user = req.user?.id
      const page = parseInt(req.query.page as string) || 1;
      const perPage = parseInt(req.query.per_page as string) || 20;
      const status = req.query.status as string | undefined;
      const userId = req.query.user_id as string | undefined;
  
      const where: any = {};
      if (status) where.status = status;
      if (userId) where.user_id = userId;
  
      const orders = await prisma.order.findMany({
        where,
        skip: (page - 1) * perPage,
        take: perPage,
        include: { items:true},
      });
  
      const total = await prisma.order.count({ where });
  
      return res.status(200).json({
        orders,
        page,
        per_page: perPage,
        total,
      });
    } catch (error) {
      console.error("Error fetching orders:", error);
      return res.status(500).json({ message: "An unexpected error occurred." });
    }
  });

  const getAllOrders = Asyncly(async (req, res) => {
    try {
      const page = parseInt(req.query.page as string) || 1;
      const perPage = parseInt(req.query.per_page as string) || 20;
      const status = req.query.status as string | undefined;
  
      const where: any = {};
      if (status) {
        where.status = status;
      }
  
      const [orders, total] = await Promise.all([
        prisma.order.findMany({
          where,
          skip: (page - 1) * perPage,
          take: perPage,
          include: {
            items: true,
          },
        }),
        prisma.order.count({ where }),
      ]);
  
      return res.status(200).json({
        orders,
        total,
        page,
        per_page: perPage,
      });
    } catch (error) {
      logger.error('Error fetching all orders:', error);
      return res.status(500).json({ error: 'Internal server error' });
    }
  });
  
  


  export const orderController = {
    createOrder,
    getOrderById,
    updateOrderStatus,
    getOrders,
    getAllOrders
  }