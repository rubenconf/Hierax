import { PrismaClient } from '@prisma/client';

const prisma = new PrismaClient();

export class NotesService {
  all() {
    return prisma.note.findMany();
  }

  async create(data) {
    await fetch('https://search.example.org/index', { method: 'POST' });
    return prisma.note.create({ data });
  }
}
