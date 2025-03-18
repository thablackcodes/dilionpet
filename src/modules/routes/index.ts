import express from 'express';
const router = express.Router();

import { authRoutes } from './auth.routes';
import { productsRoutes } from './products.routes';
import { ordersRoutes } from './order.routes';


const defaultRoutes = [
  {
    path: '/auth',
    route: authRoutes,
  },
  {
    path: '/products',
    route: productsRoutes,
  },
  {
    path: '/orders',
    route: ordersRoutes,
  },
  
];

defaultRoutes.forEach((route) => {
  router.use(route.path, route.route);
});

export default router;
