export interface AuthUser {
    id: string;
    email: string;
    name: string;
    role: string;
  }
  
  declare global {
    namespace Express {
      interface Response {
        paginatedResults?: {
          results: unknown[];
          pagination: IPaginationResponse;
        };
      }
      interface Request {
        user: AuthUser;
      }
    }
  }
  
  export interface IPaginationResponse {
    currentPage: number;
    totalPages: number;
    limit: number;
  }
  
  export interface IPaginatedEntityResponse<T> {
    results: T[];
    pagination: IPaginationResponse;
  }
  
  export interface TokenResponse {
    access_token: string;
    token_type?: string;
    expires_in?: number;
    refresh_token?: string;
    businessId?: string;
    expiresAt?: string;
  }
  