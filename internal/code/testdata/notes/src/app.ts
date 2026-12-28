import express from 'express';
import { notes } from './notes.router';

const app = express();
app.use('/notes', notes);
app.listen(process.env.PORT);
