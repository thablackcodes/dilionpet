import http from 'http';
import app from '../server';
import { PrismaClient } from '@prisma/client';
import { logger, config } from '../config';


const prisma = new PrismaClient();
const server = http.createServer(app);

// Function to start the server
const startApp = async () => {
  try {
    // Connect to the database
    await prisma.$connect();
    logger.info(`\x1b[32mDB:\x1b[0m SQL Connected`);
    
    // Start the server
    server.listen(config.PORT, '0.0.0.0', () => {
      logger.info(`\x1b[36mServer:\x1b[0m Running on http://localhost:${config.PORT}`);
    });
  } catch (error) {
    logger.error(`\x1b[31mError:\x1b[0m Failed to start server`, error);
    process.exit(1);
  }
};

// Handle graceful shutdown
const gracefulShutdown = async () => {
  logger.info(`\x1b[33mServer:\x1b[0m Shutting down...`);
  await prisma.$disconnect();
  logger.info(`\x1b[32mDB:\x1b[0m Disconnected`);
  process.exit(0);
};

// Handle termination signals
process.on('SIGINT', gracefulShutdown);
process.on('SIGTERM', gracefulShutdown);
process.on('unhandledRejection', (err) => {
  logger.error(`\x1b[31mUnhandled Rejection:\x1b[0m`, err);
});
process.on('uncaughtException', (err) => {
  logger.error(`\x1b[31mUncaught Exception:\x1b[0m`, err);
  process.exit(1);
});

// Start the app
startApp();