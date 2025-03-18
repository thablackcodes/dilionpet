import express from 'express';
import { productController } from '../products/products.controller';
import { requireAuth, validate } from '../../middlewares/index';
import { productValidation } from '../products/products.validation';



const productsRoutes = express.Router();




productsRoutes.post(
    '/create',
    validate(productValidation.createProductSchema),
    requireAuth,
    productController.createProduct,
)

productsRoutes.get(
    '/get-products',
    // requireAuth,
    productController.getProducts,
)

productsRoutes.get(
    '/get-product/:productId',
    requireAuth,
    productController.getProductById,
)

productsRoutes.put(
    '/update-product/:productId',
    validate(productValidation.updateProductSchema),
    requireAuth,
    productController.updateProduct,
)

productsRoutes.delete(
    '/delete-product/:productId',
    requireAuth,
    productController.deleteProduct,
)

export {productsRoutes}