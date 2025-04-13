import { PrismaClient } from '@prisma/client';
import bcrypt from 'bcrypt';

const prisma = new PrismaClient();
const saltRounds = 10; 

async function createAdmin() {
  const email = 'admin@example.com';
  const password = 'testAdmin1$';


  const hashedPassword = await bcrypt.hash(password, saltRounds);

  const existingAdmin = await prisma.user.findUnique({
    where: { email },
  });

  if (existingAdmin) {
    console.log('Admin already exists');
    return;
  }

  // Create the admin user
  const admin = await prisma.user.create({
    data: {
      email: email,
      phone_number:"07087701706",
      password: hashedPassword,
      first_name: 'Test',
      last_name: 'Admin',
      role: 'admin',
      is_active: true,
    },
  });

  console.log('Admin user created:', admin);
}

async function main() {
  await createAdmin();
}

main()
  .catch((e) => {
    console.error(e);
    process.exit(1);
  })
  .finally(async () => {
    await prisma.$disconnect();
  });
