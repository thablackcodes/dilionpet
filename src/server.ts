import express, { Request, Response, NextFunction } from 'express';
import helmet from 'helmet';
import cors from 'cors';
import morgan from 'morgan';
import cookieParser from 'cookie-parser';
import httpStatus from 'http-status';
import { errorHandler} from './utils';
import { logger } from './config';
import apiRouter from './modules/routes';
import { setupSwagger } from './swagger';
// import { paymentController } from './modules/payments/checkout';

const app = express();

app.use(cookieParser());

// Security middleware
app.use(helmet());
app.use(cors());


// Middleware to parse JSON bodies
app.use(express.json());
app.use(express.urlencoded({ extended: true }));

// Request logging
app.use(morgan('combined'));

// Custom logging middleware
app.use((req: Request, res: Response, next: NextFunction) => {
  logger.info(`${req.method} ${req.url} - Body: ${JSON.stringify(req.body)}`);
  next();
});

// API Documentation
setupSwagger(app);

// Base Route
app.get('/', (req: Request, res: Response) => {
  res.send('Hello, Welcome to the Di-Lion Pet API!');
});

// API Routes
app.use('/api/v1', apiRouter);

// Catch-all for unknown routes
app.all('*', (req: Request, res: Response) => {
  res.status(httpStatus.NOT_FOUND).json({
    success: false,
    message: `Can't find ${req.originalUrl} on this server!`,
  });
});

// Error Handling
app.use(errorHandler);

export default app;
