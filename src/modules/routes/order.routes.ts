import express from 'express';
import { orderController } from '../orders/orders.controllers';
import { requireAuth, validate } from '../../middlewares/index';
import { orderValidation } from '../orders/orders.validations';

const ordersRoutes = express.Router();




ordersRoutes.post(
    '/create-order',
    requireAuth,
    validate(orderValidation.createOrderSchema),
    orderController.createOrder,
    )



    ordersRoutes.get(
    '/get-orders',
    requireAuth,
    orderController.getOrders
)


ordersRoutes.get(
    '/get-order/:orderId',
    requireAuth,
    orderController.getOrderById
)

export {ordersRoutes}