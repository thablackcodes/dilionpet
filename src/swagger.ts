import swaggerJsdoc from 'swagger-jsdoc';
import swaggerUi from 'swagger-ui-express';
import { Express } from 'express';


const options: swaggerJsdoc.Options = {
  failOnErrors: true,
  definition: {
    openapi: '3.0.0',
    info: {
      title: 'Dilion Pet API',
      version: '1.0.0',
      description: 'API for DiLion Pet API',
    },
    servers: [
      {
        url: 'https://dilionpet.onrender.com',
        description: 'Prod development server',
      },
      {
        url: 'http://localhost:5050',
        description: 'Local development server',
      },
    ],
    components: {
      securitySchemes: {
        BearerAuth: {
          type: 'http',
          scheme: 'bearer',
          bearerFormat: 'JWT',
        },
      },
      schemas: {
        ErrorResponse: {
          type: 'object',
          properties: {
            statusCode: {
              type: 'integer',
              example: 400,
            },
            message: {
              type: 'string',
              example: 'Bad request',
            },
            stack: {
              type: 'string',
              example: 'Error: Bad request\n    at ...',
            },
          },
        },
      },
    },
  },
  apis: ['./src/modules/routes/*.ts', './dist/modules/routes/*.js', ], 
};

const swaggerSpec = swaggerJsdoc(options);

export const setupSwagger = (app: Express): void => {

  // Serve Swagger UI
  app.use('/api-docs', swaggerUi.serve, swaggerUi.setup(swaggerSpec));

  // Serve Swagger JSON
  app.get('/api-docs.json', (req, res) => {
    res.setHeader('Content-Type', 'application/json');
    res.send(swaggerSpec);
  });
};