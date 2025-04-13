import express from 'express';
import { productController } from '../products/products.controller';
import { requireAuth, requireAdmin, validate } from '../../middlewares/index';
import { productValidation } from '../products/products.validation';



const productsRoutes = express.Router();




/**
 * @swagger
 * /products/create:
 *   post:
 *     summary: Create a new product
 *     tags: [Products]
 *     security:
 *       - BearerAuth: []
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             $ref: '#/components/schemas/CreateProduct'
 *     responses:
 *       201:
 *         description: Product created successfully.
 *       400:
 *         description: Validation error or invalid input.
 *       401:
 *         description: Unauthorized. Authentication failed.
 *       500:
 *         description: Internal server error.
 */
productsRoutes.post(
    '/create',
    validate(productValidation.createProductSchema),
    requireAuth,
    requireAdmin,
    productController.createProduct,
  );


  /**
 * @swagger
 * /products/get-products:
 *   get:
 *     summary: Get a list of products
 *     tags: [Products]
 *     responses:
 *       200:
 *         description: List of products retrieved successfully.
 *         content:
 *           application/json:
 *             schema:
 *               type: array
 *               items:
 *                 $ref: '#/components/schemas/Product'
 *       500:
 *         description: Internal server error.
 */
productsRoutes.get(
    '/get-products',
    productController.getProducts,
  );


/**
 * @swagger
 * /products/get-product/{productId}:
 *   get:
 *     summary: Get a product by ID
 *     tags: [Products]
 *     security:
 *       - BearerAuth: []
 *     parameters:
 *       - name: productId
 *         in: path
 *         required: true
 *         schema:
 *           type: string
 *     responses:
 *       200:
 *         description: Product details retrieved successfully.
 *         content:
 *           application/json:
 *             schema:
 *               $ref: '#/components/schemas/Product'
 *       401:
 *         description: Unauthorized. Authentication failed.
 *       404:
 *         description: Product not found.
 *       500:
 *         description: Internal server error.
 */
productsRoutes.get(
    '/get-product/:productId',
    requireAuth,
    productController.getProductById,
  );


/**
 * @swagger
 * /products/update-product/{productId}:
 *   put:
 *     summary: Update a product
 *     tags: [Products]
 *     security:
 *       - BearerAuth: []
 *     parameters:
 *       - name: productId
 *         in: path
 *         required: true
 *         schema:
 *           type: string
 *     requestBody:
 *       required: true
 *       content:
 *         application/json:
 *           schema:
 *             $ref: '#/components/schemas/UpdateProduct'
 *     responses:
 *       200:
 *         description: Product updated successfully.
 *       400:
 *         description: Validation error or invalid input.
 *       401:
 *         description: Unauthorized. Authentication failed.
 *       404:
 *         description: Product not found.
 *       500:
 *         description: Internal server error.
 */
productsRoutes.put(
    '/update-product/:productId',
    validate(productValidation.updateProductSchema),
    requireAuth,
    requireAdmin,
    productController.updateProduct,
  );


/**
 * @swagger
 * /products/delete-product/{productId}:
 *   delete:
 *     summary: Delete a product
 *     tags: [Products]
 *     security:
 *       - BearerAuth: []
 *     parameters:
 *       - name: productId
 *         in: path
 *         required: true
 *         schema:
 *           type: string
 *     responses:
 *       200:
 *         description: Product deleted successfully.
 *       401:
 *         description: Unauthorized. Authentication failed.
 *       404:
 *         description: Product not found.
 *       500:
 *         description: Internal server error.
 */
productsRoutes.delete(
    '/delete-product/:productId',
    requireAuth,
    requireAdmin,
    productController.deleteProduct,
  );


  /**
 * @swagger
 * /categories:
 *   get:
 *     summary: Get all categories
 *     tags: [Products]
 *     responses:
 *       200:
 *         description: A list of product categories
 *         content:
 *           application/json:
 *             schema:
 *               items:
 *                 type: string
 *       500:
 *         description: Internal server error
 */
productsRoutes.get(
  '/categories',
  productController.getCategories
)


/**
 * @swagger
 * /{category}:
 *   get:
 *     summary: Get products by category
 *     tags: [Products]
 *     parameters:
 *       - in: path
 *         name: category
 *         required: true
 *         description: Category to fetch products for
 *         schema:
 *           type: string
 *     responses:
 *       200:
 *         description: A list of products for the given category
 *         content:
 *           application/json:
 *             schema:
 *               items:
 *                 type: object
 *                 properties:
 *                   id:
 *                     type: string
 *                   name:
 *                     type: string
 *                   price:
 *                     type: number
 *                   description:
 *                     type: string
 *       400:
 *         description: Invalid category
 *       404:
 *         description: No products found for this category
 *       500:
 *         description: Internal server error
 */
productsRoutes.get(
  '/:category',
  productController.getCategoryProducts
)

export {productsRoutes}