import { Router } from 'express';
import { requireLogin } from './login';
import { NotesService } from './notes.service';

const service = new NotesService();
export const notes = Router();

notes.get('/', async (req, res) => res.json(await service.all()));
notes.post('/', requireLogin, async (req, res) => res.json(await service.create(req.body)));
