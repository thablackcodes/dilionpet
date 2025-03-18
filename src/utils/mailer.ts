import axios from "axios";
import crypto from "crypto";
import httpStatus from "http-status";
import { config,logger } from "../config";




export class EmailService {
  private static generateOtp(): string {
    return crypto.randomInt(1000, 9999).toString();
  }

  static async sendOtp(recipient: string) {
    try {
      if (!recipient) {
        throw new Error("Recipient email is required");
      }

      const otp = this.generateOtp();
      logger.info("Generated OTP:", otp);
      console.log(otp, "generated")

      const payload = {
        client_id: config.LENHUB_ID,
        subject: "Your One-Time Password (OTP)",
        message:  `

  Hello ${recipient || "User"},

  Your One-Time Password (OTP) is: **${otp}**  
  Please use this code to complete your verification process.  

  If you did not request this OTP, please ignore this message.  

  Regards,  
  Di-lionPet Store`,

        Sender_id: config.SENDER_ID,
        recipient,
        greetings: "Dear User",
      };

      const headers = {
        accept: "application/json",
        "content-type": "application/json",
        Authorization: `Bearer ${config.LENHUB_API_KEY}`,
      };

      const response = await axios.post(
        "https://lenhub.com.ng/production/send/email/api",
        payload,
        { headers }
      );

      return {
        success: true,
        statusCode: httpStatus.OK,
        message: "OTP sent successfully",
        token: response.data,
        otp,
      };
    } catch (error: any) {
      console.error("Error sending OTP:", error.response?.data || error.message);

      return {
        success: false,
        statusCode: error.response?.status || httpStatus.INTERNAL_SERVER_ERROR,
        message: "Failed to send OTP",
        error: error.response?.data || error.message,
      };
    }
  }}