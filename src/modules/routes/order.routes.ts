import express from 'express';
import { orderController } from '../orders/orders.controllers';
import { requireAuth, requireAdmin,validate } from '../../middlewares/index';
import { orderValidation } from '../orders/orders.validations';

const ordersRoutes = express.Router();




/**
 * @swagger
 * /create-order:
 *   post:
 *     summary: Create a new order
 *     description: Creates a new order for the authenticated user.
 *     tags: [Orders]
 *     security:
 *       - BearerAuth: []
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             type: object
 *             properties:
 *               order_items:
 *                 type: array
 *                 items:
 *                   type: object
 *                   properties:
 *                     product_id:
 *                       type: string
 *                       example: "product-123"
 *                     quantity:
 *                       type: integer
 *                       example: 2
 *             required:
 *               - order_items
 *     responses:
 *       201:
 *         description: Order created successfully.
 *         content:
 *           application/json:
 *             schema:
 *               type: object
 *               properties:
 *                 message:
 *                   type: string
 *                   example: "Order created successfully"
 *                 order_id:
 *                   type: string
 *                   example: "order-123"
 *                 order_total_price:
 *                   type: number
 *                   example: 100.0
 *                 order_payment_status:
 *                   type: string
 *                   example: "UNPAID"
 *                 customer_id:
 *                   type: string
 *                   example: "user-123"
 *                 user_phone_number:
 *                   type: string
 *                   example: "1234567890"
 *                 placed_at:
 *                   type: string
 *                   format: date-time
 *                   example: "2023-10-01T12:34:56Z"
 *                 order_items:
 *                   type: array
 *                   items:
 *                     type: object
 *                     properties:
 *                       product_id:
 *                         type: string
 *                         example: "product-123"
 *                       quantity:
 *                         type: integer
 *                         example: 2
 *                       price_per_item:
 *                         type: number
 *                         example: 50.0
 *                       total_price:
 *                         type: number
 *                         example: 100.0
 *       400:
 *         description: Validation error or invalid input.
 *         content:
 *           application/json:
 *             schema:
 *               type: object
 *               properties:
 *                 message:
 *                   type: string
 *                   example: "Validation error"
 *                 errors:
 *                   type: array
 *                   items:
 *                     type: object
 *                     properties:
 *                       path:
 *                         type: string
 *                         example: "order_items[0].quantity"
 *                       message:
 *                         type: string
 *                         example: "Quantity must be a positive integer"
 *       401:
 *         description: Unauthorized. Authentication failed.
 *       500:
 *         description: Internal server error.
 */
ordersRoutes.post(
    '/create-order',
    requireAuth,
    validate(orderValidation.createOrderSchema),
    orderController.createOrder,
  );



/**
 * @swagger
 * /get-orders:
 *   get:
 *     summary: Get a list of orders
 *     description: Retrieves a list of orders for the authenticated user.
 *     tags: [Orders]
 *     security:
 *       - BearerAuth: []
 *     parameters:
 *       - name: page
 *         in: query
 *         description: Page number for pagination.
 *         required: false
 *         schema:
 *           type: integer
 *           example: 1
 *       - name: per_page
 *         in: query
 *         description: Number of orders per page.
 *         required: false
 *         schema:
 *           type: integer
 *           example: 10
 *       - name: status
 *         in: query
 *         description: Filter orders by status (e.g., PENDING, DELIVERED).
 *         required: false
 *         schema:
 *           type: string
 *           example: "PENDING"
 *       - name: user_id
 *         in: query
 *         description: Filter orders by user ID.
 *         required: false
 *         schema:
 *           type: string
 *           example: "user-123"
 *     responses:
 *       200:
 *         description: List of orders retrieved successfully.
 *         content:
 *           application/json:
 *             schema:
 *               type: object
 *               properties:
 *                 orders:
 *                   type: array
 *                   items:
 *                     type: object
 *                     properties:
 *                       id:
 *                         type: string
 *                         example: "order-123"
 *                       user_id:
 *                         type: string
 *                         example: "user-123"
 *                       total_amount:
 *                         type: number
 *                         example: 100.0
 *                       status:
 *                         type: string
 *                         example: "PENDING"
 *                       payment_status:
 *                         type: string
 *                         example: "UNPAID"
 *                       placed_at:
 *                         type: string
 *                         format: date-time
 *                         example: "2023-10-01T12:34:56Z"
 *                       items:
 *                         type: array
 *                         items:
 *                           type: object
 *                           properties:
 *                             product_id:
 *                               type: string
 *                               example: "product-123"
 *                             quantity:
 *                               type: integer
 *                               example: 2
 *                             price_per_item:
 *                               type: number
 *                               example: 50.0
 *                             total_price:
 *                               type: number
 *                               example: 100.0
 *                 page:
 *                   type: integer
 *                   example: 1
 *                 per_page:
 *                   type: integer
 *                   example: 10
 *                 total:
 *                   type: integer
 *                   example: 100
 *       401:
 *         description: Unauthorized. Authentication failed.
 *       500:
 *         description: Internal server error.
 */
ordersRoutes.get(
    '/get-orders',
    requireAuth,
    orderController.getOrders
  );


/**
 * @swagger
 * /get-order/{orderId}:
 *   get:
 *     summary: Get an order by ID
 *     description: Retrieves details of a specific order by its ID.
 *     tags: [Orders]
 *     security:
 *       - BearerAuth: []
 *     parameters:
 *       - name: orderId
 *         in: path
 *         description: The ID of the order to retrieve.
 *         required: true
 *         schema:
 *           type: string
 *           example: "order-123"
 *     responses:
 *       200:
 *         description: Order details retrieved successfully.
 *         content:
 *           application/json:
 *             schema:
 *               type: object
 *               properties:
 *                 id:
 *                   type: string
 *                   example: "order-123"
 *                 user_id:
 *                   type: string
 *                   example: "user-123"
 *                 total_amount:
 *                   type: number
 *                   example: 100.0
 *                 status:
 *                   type: string
 *                   example: "PENDING"
 *                 payment_status:
 *                   type: string
 *                   example: "UNPAID"
 *                 placed_at:
 *                   type: string
 *                   format: date-time
 *                   example: "2023-10-01T12:34:56Z"
 *                 items:
 *                   type: array
 *                   items:
 *                     type: object
 *                     properties:
 *                       product_id:
 *                         type: string
 *                         example: "product-123"
 *                       quantity:
 *                         type: integer
 *                         example: 2
 *                       price_per_item:
 *                         type: number
 *                         example: 50.0
 *                       total_price:
 *                         type: number
 *                         example: 100.0
 *       401:
 *         description: Unauthorized. Authentication failed.
 *       404:
 *         description: Order not found.
 *       500:
 *         description: Internal server error.
 */
ordersRoutes.get(
    '/get-order/:orderId',
    requireAuth,
    orderController.getOrderById
  );

/**
 * @swagger
 * /orders/getall:
 *   get:
 *     summary: Get all orders (admin only)
 *     description: Retrieves all orders placed on the platform. Requires admin access.
 *     tags: [Orders]
 *     security:
 *       - bearerAuth: []
 *     parameters:
 *       - in: query
 *         name: page
 *         schema:
 *           type: integer
 *         description: Page number for pagination
 *       - in: query
 *         name: per_page
 *         schema:
 *           type: integer
 *         description: Number of orders per page
 *       - in: query
 *         name: status
 *         schema:
 *           type: string
 *         description: Filter orders by status (e.g., PENDING, SHIPPED, DELIVERED)
 *     responses:
 *       200:
 *         description: A list of orders
 *         content:
 *           application/json:
 *             schema:
 *               type: object
 *               properties:
 *                 orders:
 *                   type: array
 *                   items:
 *                     $ref: '#/components/schemas/Order'
 *                 total:
 *                   type: integer
 *                 page:
 *                   type: integer
 *                 per_page:
 *                   type: integer
 *       401:
 *         description: Unauthorized
 *       403:
 *         description: Forbidden (Admin access required)
 */

ordersRoutes.get(
  '/getall',
  requireAuth,
  requireAdmin,
  orderController.getAllOrders
)

/**
 * @swagger
 * /orders/update-status/{orderId}:
 *   patch:
 *     summary: Update order status (admin only)
 *     description: Updates the status of an order. Only accessible to admins.
 *     tags: [Orders]
 *     security:
 *       - bearerAuth: []
 *     parameters:
 *       - in: path
 *         name: orderId
 *         required: true
 *         schema:
 *           type: string
 *         description: ID of the order to update
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             type: object
 *             required:
 *               - status
 *             properties:
 *               status:
 *                 type: string
 *                 example: SHIPPED
 *                 description: New status of the order (e.g., PENDING, SHIPPED, DELIVERED, CANCELLED)
 *     responses:
 *       200:
 *         description: Order status updated successfully
 *         content:
 *           application/json:
 *             schema:
 *               $ref: '#/components/schemas/Order'
 *       400:
 *         description: Invalid request data
 *       401:
 *         description: Unauthorized
 *       403:
 *         description: Forbidden (Admin access required)
 *       404:
 *         description: Order not found
 */
ordersRoutes.patch(
  '/update-status/:orderId',
  requireAuth,
  requireAdmin,
  validate(orderValidation.updateStatusSchema),
  orderController.updateOrderStatus
)

export {ordersRoutes}