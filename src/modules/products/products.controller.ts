import { Request, Response } from "express";
import { PrismaClient, PetCategoryEnum } from "@prisma/client";
import { productValidation} from "./products.validation";
import { z } from "zod";
import httpStatus from 'http-status';
import { Asyncly, ApiError  } from "../../middlewares";
import { logger } from "../../config";


const prisma = new PrismaClient();

// Create a new product admin acess 
const createProduct = Asyncly(async (req: Request, res: Response) => {
    try {
        const data = productValidation.createProductSchema.parse(req.body);

        const newProduct = await prisma.product.create({
            data: {
                name: data.name,
                description: data.description,
                price: data.price,
                quantity: data.quantity,
                category: data.category,
                product_status: data.product_status,
            },
        });

        return res.status(httpStatus.CREATED).json({
            message: "Product created successfully",
            product_id: newProduct.id,
        });
    } catch (error) {
        logger.error(error);
        if (error instanceof z.ZodError) {
            return res.status(httpStatus.BAD_REQUEST).json({ message: error.errors });
        }
        return res.status(httpStatus.INTERNAL_SERVER_ERROR).json({ message: "An unexpected error occurred." });
    }
});

// Get all products with pagination and filtering
const getProducts = Asyncly(async (req: Request, res: Response) => {
    try {
        const page = parseInt(req.query.page as string) || 1;
        const perPage = parseInt(req.query.per_page as string) || 10;
        const category = req.query.category as PetCategoryEnum | undefined;
        const minPrice = parseFloat(req.query.min_price as string);
        const maxPrice = parseFloat(req.query.max_price as string);
        const search = req.query.search as string | undefined;

        const where: any = {};
        if (category) where.category = category;
        if (minPrice) where.price = { gte: minPrice };
        if (maxPrice) where.price = { ...where.price, lte: maxPrice };
        if (search) where.name = { contains: search, mode: "insensitive" };

        const products = await prisma.product.findMany({
            where,
            skip: (page - 1) * perPage,
            take: perPage,
        });

        const total = await prisma.product.count({ where });

        return res.status(httpStatus.OK).json({
            products,
            page,
            per_page: perPage,
            total,
        });
    } catch (error) {
        logger.error("Error fetching products:", error);
        return res.status(httpStatus.INTERNAL_SERVER_ERROR).json({ message: "An unexpected error occurred." });
    }
});

// Get a product by ID user and admin
const getProductById = Asyncly(async (req: Request, res: Response) => {
    try {
        const productId = req.params.productId;
        const product = await prisma.product.findUnique({
            where: { id: productId },
        });

        if (!product) {
            throw new ApiError(httpStatus.NOT_FOUND, "Product not found.");
        }

        return res.status(httpStatus.OK).json({ product });
    } catch (error) {
        logger.error("Error fetching product:", error);
        if (error instanceof ApiError) {
            return res.status(error.statusCode).json({ message: error.message });
        }
        return res.status(httpStatus.INTERNAL_SERVER_ERROR).json({ message: "An unexpected error occurred." });
    }
});

// Update a product admin acess 
const updateProduct = Asyncly(async (req: Request, res: Response) => {
    try {
        const productId = req.params.productId;
        const data = productValidation.updateProductSchema.parse(req.body);

        const product = await prisma.product.update({
            where: { id: productId },
            data,
        });

        if (!product) {
            throw new ApiError(httpStatus.NOT_FOUND, "Product not found.");
        }

        return res.status(httpStatus.OK).json({
            message: "Product updated successfully",
            product_id: product.id,
        });
    } catch (error) {
        logger.error(error);
        return res.status(httpStatus.INTERNAL_SERVER_ERROR).json(error);
    }
});

// Delete a product admin access
const deleteProduct = Asyncly(async (req: Request, res: Response) => {
    try {
        const productId = req.params.productId;
        await prisma.product.delete({
            where: { id: productId },
        });

        return res.status(httpStatus.OK).json({ message: "Product deleted successfully" });
    } catch (error) {
        logger.error("Error deleting product:", error);
        return res.status(httpStatus.INTERNAL_SERVER_ERROR).json(error);
    }
});

const getCategoryProducts =Asyncly( async (req: Request, res: Response) => {
    const { category } = req.params;
  
    try {
        const categoryUpperCase = category.toUpperCase() as PetCategoryEnum;
      
      const products = await prisma.product.findMany({
        where: { category: categoryUpperCase },
      });
  
      if (products.length === 0) {
        throw new ApiError(httpStatus.BAD_REQUEST,`No products found for category ${category}`);
      }
  
      return res.status(httpStatus.OK).json({ products });
    } catch (error) {
      logger.error('Error fetching products for category:', error);
      return res.status(httpStatus.INTERNAL_SERVER_ERROR).json({ message: 'Internal server error' });
    }
  });

  const getCategories = Asyncly(async (req: Request, res: Response) => {
    try {
      const categories = await prisma.product.findMany({
        distinct: ['category'],
        select: { category: true },
      });
      
      if (categories.length === 0) {
        throw new ApiError(httpStatus.BAD_REQUEST, "no category found")
      }
  
      return res.status(httpStatus.OK).json({
        categories: categories.map((item) => item.category),
      });
    } catch (error) {
      console.error('Error fetching categories:', error);
      return res.status(httpStatus.INTERNAL_SERVER_ERROR).json(error);
    }
  });
  

export const productController ={
    createProduct,
    getProducts,
    getProductById,
    updateProduct,
    deleteProduct,
    getCategories,
    getCategoryProducts
}